// Command configapp is every service in the envstack config example. It
// reads its settings from a YAML file: the path in CONFIG_FILE, else the
// one after --config, else ./config/<role>.yaml from the folder it runs
// in, where <role> is ROLE. It listens on http.addr and answers GET
// /config with what it read, whether its cache answered and where the
// file came from.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"
)

type settings struct {
	Name string `yaml:"name"`
	HTTP struct {
		Addr string `yaml:"addr"`
	} `yaml:"http"`
	Cache struct {
		Enabled bool   `yaml:"enabled"`
		Addr    string `yaml:"addr"`
	} `yaml:"cache"`
	Platforms struct {
		URL string `yaml:"url"`
	} `yaml:"platforms"`
}

func main() {
	file := flag.String("config", "", "the config file")
	flag.Parse()
	path := os.Getenv("CONFIG_FILE")
	if path == "" {
		path = *file
	}
	if path == "" {
		path = filepath.Join("config", os.Getenv("ROLE")+".yaml")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	var s settings
	if err := yaml.Unmarshal(b, &s); err != nil {
		log.Fatalf("%s: %v", path, err)
	}
	abs, _ := filepath.Abs(path)
	http.HandleFunc("GET /config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"name": s.Name, "file": abs, "http_addr": s.HTTP.Addr,
			"cache": cacheState(s), "cache_addr": s.Cache.Addr, "platforms_url": s.Platforms.URL,
		})
	})
	log.Printf("%s read %s, listening on %s", s.Name, path, s.HTTP.Addr)
	log.Fatal(http.ListenAndServe(s.HTTP.Addr, nil))
}

// cacheState says off when the config turns the cache off, ok when it
// answers PING, and down otherwise.
func cacheState(s settings) string {
	if !s.Cache.Enabled {
		return "off"
	}
	host := s.Cache.Addr
	if u, err := url.Parse(s.Cache.Addr); err == nil && u.Host != "" {
		host = u.Host
	}
	c, err := net.DialTimeout("tcp", host, time.Second)
	if err != nil {
		return "down"
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	c.Write([]byte("PING\r\n"))
	line, _ := bufio.NewReader(c).ReadString('\n')
	if line == "+PONG\r\n" {
		return "ok"
	}
	return "down"
}
