package log

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"time"
)

type LogLevel int

const (
	DEBUG LogLevel = iota
	INFO
	WARNING
	ERROR
)

const DEFAULT_LOG_LEVEL LogLevel = INFO

var logLevelName = map[LogLevel]string{
	DEBUG:   "DEBUG",
	INFO:    "INFO",
	WARNING: "WARNING",
	ERROR:   "ERROR",
}

var nameLogLevel = map[string]LogLevel{
	"DEBUG":   DEBUG,
	"INFO":    INFO,
	"WARNING": WARNING,
	"ERROR":   ERROR,
}

func (ll LogLevel) String() string {
	return logLevelName[ll]
}

func determineLogLevel(logLevel []LogLevel) LogLevel {
	if len(logLevel) == 0 {
		return INFO
	}

	if logLevel[0] > 3 {
		return INFO
	}

	return logLevel[0]
}

var stdOut io.Writer = os.Stdout
var stdErr io.Writer = os.Stdin

// Unless overwritten use INFO as default log level
var getEnv = func(k string) string {
	switch k {
	case "LOG_LEVEL":
		return "INFO"
	default:
		return ""
	}
}

func logLevelShouldLog(logLevel LogLevel) bool {
	// Use env configured string or package default
	configuredLogLevelString := getEnv("LOG_LEVEL")
	configuredLogLevel := DEFAULT_LOG_LEVEL
	if configuredLogLevelString != "" {
		configuredLogLevel = nameLogLevel[configuredLogLevelString]
	}

	return logLevel >= configuredLogLevel
}

func Configure(stdout, stderr io.Writer, getenv func(string) string) {
	if stdout != nil {
		stdOut = stdout
	}
	if stderr != nil {
		stdErr = stderr
	}
	getEnv = getenv
}

func Log(source string, msg string, logLevel ...LogLevel) {
	ll := determineLogLevel(logLevel)

	if !logLevelShouldLog(ll) {
		return
	}

	var builtMsg strings.Builder

	// Write datetime
	t := time.Now()
	t.UTC()
	fmt.Fprintf(&builtMsg, "%d-%d-%dT%d:%d:%dZ", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second())

	// Write log level
	fmt.Fprintf(&builtMsg, " [%s] ", ll.String())

	// Write source
	fmt.Fprintf(&builtMsg, "%s: %s\n", source, msg)

	// Write out
	if determineLogLevel(logLevel) == ERROR {
		fmt.Fprint(stdErr, builtMsg.String())
	} else {
		fmt.Fprint(stdOut, builtMsg.String())
	}
}

func LogAndError(source string, msg string) error {
	Log(source, msg, DEBUG)
	return errors.New(msg)
}

func format(v reflect.Value) string {
	switch v.Kind() {
	case reflect.String:
		return `"` + fmt.Sprintf("%s", v.String()) + `"`
	case reflect.Float32:
		fallthrough
	case reflect.Float64:
		return `"` + fmt.Sprintf("%f", v.Float()) + `"`
	case reflect.Int:
		fallthrough
	case reflect.Int8:
		fallthrough
	case reflect.Int16:
		fallthrough
	case reflect.Int32:
		fallthrough
	case reflect.Int64:
		return `"` + fmt.Sprintf("%d", v.Int()) + `"`
	case reflect.Bool:
		if v.Bool() {
			return `"true"`
		}
		return `"false"`
	case reflect.Interface:
		fallthrough
	case reflect.Struct:
		fallthrough
	case reflect.Func:
		fallthrough
	case reflect.Chan:
		fallthrough
	case reflect.Map:
		return `"` + v.Type().String() + `"`
	case reflect.Slice:
		fallthrough
	case reflect.Array:
		return formatContainer(v) 
	case reflect.Invalid:
		return `"invalid kind"`
	case reflect.Pointer:
		fallthrough
	case reflect.UnsafePointer:
		return format(v.Elem())
	case reflect.Complex128:
		fallthrough
	case reflect.Complex64:
		return `"complex"`
	}
	return `"unknown kind"`
}

func formatContainer(v reflect.Value) string {
	var b strings.Builder
	b.WriteString("[")
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		for i := range v.Len() {
			b.WriteString(format(v.Index(i)))
			if i != v.Len() - 1 {
				b.WriteString(", ")
			}
		}
	} else {
		return "error not slice"
	}	
	b.WriteString("]")
	return b.String()
}

func formatLine(f string, v reflect.Value) string {
	return `"` + f + `": ` + format(v)
}

func LogStruct(source string, s any, level LogLevel) {
	typ := reflect.TypeOf(s)
	val := reflect.ValueOf(s)
	if typ.Kind() != reflect.Struct {
		return
	}
	var b strings.Builder
	b.WriteString(
`{`,
	)
	b.WriteString("\n")
	for f, v := range val.Fields() {
		b.WriteString("  ")
		b.WriteString(formatLine(f.Name, v))
		b.WriteString(",")
		b.WriteString("\n")
	}
	b.WriteString(
`}`,
	)
	Log(source, b.String(), level)
}

func LogJson(source string, j map[string]any, level LogLevel) {
	var b strings.Builder
	b.WriteString(
`{`,
	)
	b.WriteString("\n")
	for f, v := range j {
		b.WriteString("  ")
		b.WriteString(formatLine(f, reflect.ValueOf(v)))
		b.WriteString(",")
		b.WriteString("\n")
	}
	b.WriteString(
`}`,
	)
	Log(source, b.String(), level)
}
