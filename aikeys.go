package main

import (
	"encoding/json"
	"sync"
)

// The keys of those asked for text are one secret of the system, as the
// sign-ins are: by vendor, read the first time one is wanted.
const aiSecret = "ai-keys"

var aiKeys struct {
	sync.Mutex
	read bool
	of   map[string]string
	// Why they could not be read, nil when they were.
	unread error
}

// aiKey returns the key kept for a vendor, "" for none.
func aiKey(vendor string) string {
	aiKeys.Lock()
	defer aiKeys.Unlock()
	if !aiKeys.read {
		aiKeys.read, aiKeys.of = true, map[string]string{}
		aiKeys.unread = readSecret(aiSecret, &aiKeys.of)
	}
	return aiKeys.of[vendor]
}

// saveAIKey keeps the key of a vendor, or forgets it when given "".
func saveAIKey(vendor, key string) error {
	aiKey(vendor) // read first
	aiKeys.Lock()
	defer aiKeys.Unlock()
	// Not over those that could not be read: read again first, the
	// passwords of the system may be open since.
	if aiKeys.unread != nil {
		if aiKeys.unread = readSecret(aiSecret, &aiKeys.of); aiKeys.unread != nil {
			return aiKeys.unread
		}
	}
	if key == "" {
		delete(aiKeys.of, vendor)
	} else {
		aiKeys.of[vendor] = key
	}
	if len(aiKeys.of) == 0 {
		return secrets.Delete(aiSecret)
	}
	data, err := json.Marshal(aiKeys.of)
	if err != nil {
		return err
	}
	return secrets.Set(aiSecret, data)
}
