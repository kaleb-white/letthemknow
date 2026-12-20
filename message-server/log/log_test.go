package log_test

import (
	"os"
	"strings"
	"testing"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

func getenv(k string) string {
	switch k {
	case "LOG_LEVEL":
		return "WARNING"
	default:
		return ""
	}
}

func TestConfigureConfigurationPreventsWriting(t *testing.T) {
	buf := strings.Builder{}
	log.Configure(&buf, os.Stderr, getenv)
	log.Log("test", "test", log.INFO)

	if buf.Len() > 0 {
		t.Errorf("Log logged when it shouldn't have: %s", buf.String())
	}
}

func TestLogWritesToStdOut(t *testing.T) {
	buf := strings.Builder{}
	log.Configure(os.Stdout, &buf, getenv)
	log.Log("test", "test", log.ERROR)

	if buf.Len() == 0 {
		t.Errorf("Log didn't log when it should have: %s", buf.String())
	}
}

func TestLogWritesAtMatchingLogLevel(t *testing.T) {
	buf := strings.Builder{}
	log.Configure(&buf, os.Stderr, getenv)
	log.Log("test", "test", log.WARNING)

	if buf.Len() == 0 {
		t.Errorf("Log didn't log when it should have: %s", buf.String())
	}
}

func TestLogStructDoesntPanic(t *testing.T) {
	defer func(){
		if r := recover(); r != nil {
			t.Errorf("Paniced while logging struct, err %s", r)
		}
	}()
	type myStruct struct {
		A complex128
		B map[string]string
		C []string
		D string
		E int
		F float32
		G *string
	}
	
	str := "abc"
	s := myStruct{
		A: complex(10.0, 11.1),
		B: map[string]string {"a": "b"},
		C: []string {"a", "b", "c"}, 
		D: "abc",
		E: 123,
		F: 12.3,
		G: &str,
	} 
	log.Configure(os.Stdout, os.Stderr, getenv)
	log.LogStruct("mySource", s, log.WARNING)
}
