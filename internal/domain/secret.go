package domain

// Secret is a credential. It prints as a placeholder, so logs and %v output
// cannot leak it. Reveal is the only way to read the value.
type Secret string

func (s Secret) String() string   { return "[redacted]" }
func (s Secret) GoString() string { return `domain.Secret("[redacted]")` }

// MarshalJSON keeps the placeholder in JSON as well: a struct with a secret
// must not serialize it into a response by accident.
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"[redacted]"`), nil }

// Reveal returns the credential for the request that sends it upstream.
func (s Secret) Reveal() string { return string(s) }
