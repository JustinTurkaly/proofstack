package render

import (
	"strings"
	"testing"
)

func TestPlanPageEscapesScript(t *testing.T) {
	out, err := PlanPage(Meta{Title: "t"}, map[string]string{"x": "</script><b>&"}, false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "</script><b>") {
		t.Fatal("plan data closed the script tag")
	}
	if !strings.Contains(s, `</script>`) {
		t.Fatal("expected escaped data in the page")
	}
}
