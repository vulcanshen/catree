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
	// As for the sign-ins: nothing was said to be kept, and the vendors
	// whose key was forgotten since.
	none bool
	gone map[string]bool
}

// aiKey returns the key kept for a vendor, "" for none.
func aiKey(vendor string) string {
	aiKeys.Lock()
	defer aiKeys.Unlock()
	if !aiKeys.read {
		aiKeys.read, aiKeys.of, aiKeys.gone = true, map[string]string{}, map[string]bool{}
		aiKeys.unread = readSecret(aiSecret, &aiKeys.of)
		aiKeys.none = aiKeys.unread == nil && len(aiKeys.of) == 0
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
	if aiKeys.none {
		// Said not to be there: there after all, those join what was
		// kept since, but for the ones forgotten.
		var there map[string]string
		if aiKeys.unread = readSecret(aiSecret, &there); aiKeys.unread != nil {
			return aiKeys.unread
		}
		for name, k := range there {
			if _, known := aiKeys.of[name]; !known && !aiKeys.gone[name] {
				aiKeys.of[name] = k
			}
		}
		aiKeys.none = len(there) == 0
	}
	if key == "" {
		delete(aiKeys.of, vendor)
		aiKeys.gone[vendor] = true
	} else {
		aiKeys.of[vendor] = key
		delete(aiKeys.gone, vendor)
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
