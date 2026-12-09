package web

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed ui/catalog.json
var catalogData []byte

var catalogs = func() map[string]map[string]string {
	var messages map[string]map[string]string
	if err := json.Unmarshal(catalogData, &messages); err != nil {
		panic(fmt.Sprintf("load language catalogs: %v", err))
	}
	return messages
}()

// Plural picks key.one for a count of 1 and key.other otherwise.
func Plural[N int | int64](key string, n N) string {
	if n == 1 {
		return key + ".one"
	}
	return key + ".other"
}

// T formats a catalog message without translating user-provided values.
func T(lang, key string, params ...any) string {
	messages := catalogs[lang]
	if messages == nil {
		messages = catalogs["en"]
	}
	message, ok := messages[key]
	if !ok {
		panic("missing " + lang + " catalog key " + key)
	}
	for i, value := range params {
		message = strings.ReplaceAll(message, fmt.Sprintf("{%d}", i), fmt.Sprint(value))
	}
	return message
}
