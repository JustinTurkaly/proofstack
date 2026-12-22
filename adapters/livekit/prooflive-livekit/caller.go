package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	neturl "net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/godeps/opus"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/livekit/protocol/logger"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// Topics LiveKit's own agents and apps use for text.
const (
	captionTopic = "lk.transcription"
	chatTopic    = "lk.chat"
)

// caller is one participant in a call.
type caller struct {
	name string
	room *lksdk.Room

	mu       sync.Mutex
	leaving  bool
	present  map[string]bool // who is in the call, by identity
	captions []caption       // just arrived, and not yet in order

	playing    sync.Mutex // one tone at a time
	track      *lksdk.LocalTrack
	enc        *opus.Encoder
	subscribed chan struct{} // someone is ready to hear the track
	once       sync.Once
	stop       chan struct{}
}

// join puts a participant in a room. It signs in with a token the app made,
// or makes one itself from the server's key and secret.
func join(r request) (*caller, any, error) {
	c := &caller{name: r.Client, present: map[string]bool{}, subscribed: make(chan struct{}), stop: make(chan struct{})}
	token := r.Params["token"]
	if token == "" {
		key, secret, room := r.Params["api_key"], r.Params["api_secret"], r.Params["room"]
		if key == "" || secret == "" || room == "" {
			return nil, nil, errors.New("open needs a token, or room, api_key and api_secret, in query")
		}
		who := r.Params["identity"]
		if who == "" {
			who = r.Client
		}
		at := auth.NewAccessToken(key, secret).SetIdentity(who).SetName(who).SetValidFor(time.Hour).
			SetVideoGrant(&auth.VideoGrant{RoomJoin: true, Room: room})
		if r.Params["kind"] == "agent" {
			at.SetKind(livekit.ParticipantInfo_AGENT)
		}
		var err error
		if token, err = at.ToJWT(); err != nil {
			return nil, nil, err
		}
	}
	url := r.URL
	if rest, ok := strings.CutPrefix(url, "http"); ok {
		url = "ws" + rest
	}
	for try := 1; ; try++ {
		again, err := c.enter(url, token)
		if again && try < 5 {
			continue
		}
		if err == nil {
			break
		}
		// Neither the address nor the server's answer may show the token.
		var ue *neturl.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		why := err.Error()
		if at := strings.Index(why, token); at >= 0 {
			why = strings.TrimRight(why[:at], ": ")
		}
		if strings.HasPrefix(why, "unauthorized") {
			return nil, map[string]any{"reason": why}, nil
		}
		return nil, nil, errors.New(why)
	}
	for _, p := range others(c.room) {
		c.joined(p.(*lksdk.RemoteParticipant))
	}
	return c, nil, nil
}

// enter joins the room. again says that the SDK lost its place while joining,
// and that a fresh try is due: version 2.20.1 starts reading the server's
// messages before it has kept its own offer, so an answer that comes at once
// is thrown away, and the join would only time out.
func (c *caller) enter(url, token string) (again bool, err error) {
	var room *lksdk.Room
	cb := lksdk.NewRoomCallback()
	cb.OnParticipantConnected = func(p *lksdk.RemoteParticipant) {
		if c.in(room) {
			c.joined(p)
		}
	}
	cb.OnParticipantDisconnected = func(p *lksdk.RemoteParticipant) {
		if !c.in(room) {
			return
		}
		c.mu.Lock()
		delete(c.present, p.Identity())
		c.mu.Unlock()
		c.tell("left", "", person(p))
	}
	cb.OnDisconnectedWithReason = func(reason lksdk.DisconnectionReason) {
		if c.in(room) {
			c.lost(strings.ReplaceAll(string(reason), "_", " "))
		}
	}
	// The SDK would join again on its own, and say meanwhile that everyone
	// else left. A plan has to be told that it was this one who was gone.
	cb.OnReconnecting = func() {
		if c.in(room) {
			c.lost("it lost the call")
		}
	}
	cb.OnLocalTrackSubscribed = func(*lksdk.LocalTrackPublication, *lksdk.LocalParticipant) {
		c.once.Do(func() { close(c.subscribed) })
	}
	cb.OnTrackSubscribed = func(t *webrtc.TrackRemote, _ *lksdk.RemoteTrackPublication, p *lksdk.RemoteParticipant) {
		if t.Kind() == webrtc.RTPCodecTypeAudio {
			go c.listen(t, p.Identity())
		}
	}
	cb.OnDataPacket = func(d lksdk.DataPacket, from lksdk.DataReceiveParams) {
		if u, ok := d.(*lksdk.UserDataPacket); ok {
			c.tell("data", u.Topic, map[string]any{"who": from.SenderIdentity, "data": decode(u.Payload)})
		}
	}
	cb.OnTranscriptionReceived = func(segs []*lksdk.TranscriptionSegment, p lksdk.Participant, _ lksdk.TrackPublication) {
		for _, s := range segs {
			c.caption(who(p), s.Text, s.Final, time.Now().UnixMilli())
		}
	}
	room = lksdk.NewRoom(cb)
	c.mu.Lock()
	c.room = room
	c.mu.Unlock()
	if err := room.RegisterTextStreamHandler(captionTopic, func(s *lksdk.TextStreamReader, from string) {
		text := s.ReadAll()
		if t := s.Info.Attributes["lk.transcribed_track_id"]; t != "" {
			if p := c.owner(t); p != "" {
				from = p
			}
		}
		c.caption(from, text, s.Info.Attributes["lk.transcription_final"] != "false", s.Info.Timestamp)
	}); err != nil {
		return false, err
	}
	if err := room.RegisterTextStreamHandler(chatTopic, func(s *lksdk.TextStreamReader, from string) {
		c.tell("text", chatTopic, map[string]any{"who": from, "text": s.ReadAll()})
	}); err != nil {
		return false, err
	}
	lost, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- room.JoinWithToken(url, token, lksdk.WithSinglePeerConnection(),
			lksdk.WithLogger(&lostAnswer{Logger: logger.GetDiscardLogger(), lost: sync.OnceFunc(func() { close(lost) })}))
	}()
	select {
	case err = <-done:
		return false, err
	case <-lost:
		go func() {
			if <-done == nil {
				room.Disconnect()
			}
		}()
		return true, errors.New("the server's answer came too early each time")
	}
}

// lostAnswer is the SDK's log, where the thrown away answer shows.
type lostAnswer struct {
	logger.Logger
	lost func()
}

func (l *lostAnswer) Errorw(msg string, err error, _ ...any) {
	if msg == "could not set remote description" {
		l.lost()
	}
}

// in says whether room is the one the caller is in, not one given up on.
func (c *caller) in(room *lksdk.Room) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.room == room
}

// joined tells of a participant once, whether they were there already or
// came while this one was joining.
func (c *caller) joined(p *lksdk.RemoteParticipant) {
	c.mu.Lock()
	known := c.present[p.Identity()]
	c.present[p.Identity()] = true
	c.mu.Unlock()
	if !known {
		c.tell("joined", "", person(p))
	}
}

func person(p *lksdk.RemoteParticipant) map[string]any {
	m := map[string]any{"who": p.Identity()}
	if p.Kind() == lksdk.ParticipantAgent {
		m["kind"] = "agent"
	}
	return m
}

func who(p lksdk.Participant) string {
	if p == nil {
		return ""
	}
	return p.Identity()
}

// tell says what the caller noticed, unless it is leaving: what comes after
// that isn't heard by anyone, and could pass for news on the next call.
func (c *caller) tell(event, topic string, payload map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leaving {
		return
	}
	say(line{Client: c.name, Event: event, Topic: topic, Payload: payload})
}

type caption struct {
	at int64
	is map[string]any
}

// inOrder is how long captions wait for one sent just before them: the SDK
// hands over each on its own, in no set order.
const inOrder = 30 * time.Millisecond

func (c *caller) caption(who, text string, final bool, at int64) {
	c.mu.Lock()
	c.captions = append(c.captions, caption{at, map[string]any{"who": who, "text": text, "final": final}})
	first := len(c.captions) == 1
	c.mu.Unlock()
	if !first {
		return
	}
	time.AfterFunc(inOrder, func() {
		c.mu.Lock()
		ready := c.captions
		c.captions = nil
		c.mu.Unlock()
		slices.SortStableFunc(ready, func(a, b caption) int { return cmp.Compare(a.at, b.at) })
		for _, r := range ready {
			c.tell("caption", "", r.is)
		}
	})
}

// owner is who a track belongs to.
func (c *caller) owner(sid string) string {
	for _, p := range append([]lksdk.Participant{c.room.LocalParticipant}, others(c.room)...) {
		for _, t := range p.TrackPublications() {
			if t.SID() == sid {
				return p.Identity()
			}
		}
	}
	return ""
}

func others(r *lksdk.Room) []lksdk.Participant {
	var out []lksdk.Participant
	for _, p := range r.GetRemoteParticipants() {
		out = append(out, p)
	}
	return out
}

// decode keeps JSON as it came, so a long number isn't rounded.
func decode(b []byte) any {
	if json.Valid(b) {
		return json.RawMessage(b)
	}
	return string(b)
}

// send sends text on LiveKit's chat topic, a caption on its caption topic,
// and anything else as data.
func (c *caller) send(r request) error {
	switch r.Topic {
	case chatTopic:
		text := r.Text
		if len(r.JSON) > 0 {
			text = string(r.JSON)
		}
		c.room.LocalParticipant.SendText(text, lksdk.StreamTextOptions{Topic: chatTopic})
	case captionTopic:
		cap := struct {
			Who, Text string
			Final     *bool
		}{Text: r.Text}
		if len(r.JSON) > 0 {
			if err := json.Unmarshal(r.JSON, &cap); err != nil {
				return fmt.Errorf("a caption is text, or a payload with who, text and final: %w", err)
			}
		}
		attrs := map[string]string{"lk.transcription_final": "true"}
		if cap.Final != nil && !*cap.Final {
			attrs["lk.transcription_final"] = "false"
		}
		if cap.Who != "" {
			sid := ""
			for _, p := range others(c.room) {
				for _, t := range p.TrackPublications() {
					if p.Identity() == cap.Who && t.Kind() == lksdk.TrackKindAudio {
						sid = t.SID()
					}
				}
			}
			if sid == "" {
				return fmt.Errorf("%s has made no sound to caption", cap.Who)
			}
			attrs["lk.transcribed_track_id"] = sid
		}
		c.room.LocalParticipant.SendText(cap.Text, lksdk.StreamTextOptions{Topic: captionTopic, Attributes: attrs})
		time.Sleep(2 * time.Millisecond) // the next one is later by the clock that orders them
	default:
		b := []byte(r.Text)
		if len(r.JSON) > 0 {
			b = r.JSON
		}
		return c.room.LocalParticipant.PublishDataPacket(lksdk.UserData(b), lksdk.WithDataPublishTopic(r.Topic), lksdk.WithDataPublishReliable(true))
	}
	return nil
}

// play plays a tone as the participant's microphone. It returns once the
// tone has started.
func (c *caller) play(hz, ms int) error {
	c.playing.Lock()
	if c.track == nil {
		if err := c.unmute(); err != nil {
			c.playing.Unlock()
			return err
		}
	}
	go func() {
		defer c.playing.Unlock()
		tone := newTone(hz)
		tick := time.NewTicker(frame)
		defer tick.Stop()
		buf := make([]byte, 1500)
		for range ms / int(frame.Milliseconds()) {
			select {
			case <-tick.C:
			case <-c.stop:
				return
			}
			n, err := c.enc.Encode(tone.next(), buf)
			if err != nil {
				return
			}
			if c.track.WriteSample(media.Sample{Data: append([]byte(nil), buf[:n]...), Duration: frame}, nil) != nil {
				return
			}
		}
	}()
	return nil
}

// unmute publishes the microphone and gives the others a moment to hear it,
// so the start of the first tone isn't lost.
func (c *caller) unmute() error {
	enc, err := opus.NewEncoder(rate, 1, opus.AppAudio)
	if err != nil {
		return err
	}
	t, err := lksdk.NewLocalSampleTrack(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: rate, Channels: 2})
	if err != nil {
		return err
	}
	if _, err := c.room.LocalParticipant.PublishTrack(t, &lksdk.TrackPublicationOptions{Name: "microphone", Source: livekit.TrackSource_MICROPHONE}); err != nil {
		return err
	}
	c.enc, c.track = enc, t
	select {
	case <-c.subscribed:
	case <-time.After(2 * time.Second): // no one else may be there
	}
	return nil
}

// lost ends the call for a reason that isn't the plan's.
func (c *caller) lost(why string) {
	c.mu.Lock()
	if c.leaving {
		c.mu.Unlock()
		return
	}
	c.leaving = true
	say(line{Client: c.name, Ended: why})
	c.mu.Unlock()
	close(c.stop)
	go c.room.Disconnect() // not from the SDK's own callback
}

func (c *caller) leave() {
	c.mu.Lock()
	if c.leaving {
		c.mu.Unlock()
		return
	}
	c.leaving = true
	c.mu.Unlock()
	close(c.stop)
	c.room.Disconnect()
}
