package executor

import (
	"strconv"
	"strings"
	"time"
)

func ParamValue(params string, key string) string {
	for _, part := range strings.FieldsFunc(params, func(r rune) bool {
		return r == '&' || r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		return strings.TrimSpace(value)
	}
	return ""
}

func SleepMillisDuration(params string) time.Duration {
	value := ParamValue(params, "sleepMillis")
	if value == "" {
		return 0
	}
	millis, err := strconv.Atoi(value)
	if err != nil || millis <= 0 {
		return 0
	}
	return time.Duration(millis) * time.Millisecond
}

func GlueScriptParams(executorParams string, broadcastIndex int, broadcastTotal int) []string {
	return []string{
		executorParams,
		strconv.Itoa(broadcastIndex),
		strconv.Itoa(broadcastTotal),
	}
}
