package domain

// Secret is a credential. It prints as a placeholder, so logs and %v output
// cannot leak it. Reveal is the only way to read the value.
type Secret string

func (s Secret) String() string   { return "[redacted]" }
func (s Secret) GoString() string { return `domain.Secret("[redacted]")` }

// Reveal returns the credential for the request that sends it upstream.
func (s Secret) Reveal() string { return string(s) }
