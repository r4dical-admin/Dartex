package lab

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync"
	"time"
)

const PQCProfile = "dartex-pqc-v1"

// PQC data describes one listener or route. Configuration and a single
// ordinary collector connection are distinct kinds of evidence.
type PQCSurface struct {
	ID, Protocol, Location   string
	Configured               *PQCConfiguration `json:",omitempty"`
	Reported                 *PQCConfiguration `json:",omitempty"`
	Observed                 *PQCObservation   `json:",omitempty"`
	Profile, Verdict, Reason string
}

type PQCConfiguration struct {
	Source                                         string
	Settings                                       map[string]string `json:",omitempty"`
	EnabledGroups, SupportedGroups                 []string          `json:",omitempty"`
	GroupsComplete, SupportComplete                bool              `json:",omitempty"`
	TransportRequired, PlaintextOnly, AuthComplete bool              `json:",omitempty"`
	Certificates                                   []PQCCertificate  `json:",omitempty"`
}

type PQCObservation struct {
	Version, KeyExchange, Cipher, PeerKey string           `json:",omitempty"`
	Plaintext                             bool             `json:",omitempty"`
	Certificates                          []PQCCertificate `json:",omitempty"`
}

type PQCCertificate struct {
	Subject, Issuer, SHA256, PublicKey, PublicKeyOID, Signature, SignatureOID string
	NotBefore, NotAfter                                                       string
}

func (r Result) WithPQC(surfaces ...PQCSurface) Result {
	r.PQC = append(r.PQC, surfaces...)
	return r
}

func (s *PQCSurface) Assess() {
	s.Profile = PQCProfile
	s.Verdict, s.Reason = "Unknown", "Effective algorithm and certificate coverage is incomplete."
	cfg, observation := s.Configured, s.Observed
	if cfg == nil || !cfg.GroupsComplete && !cfg.PlaintextOnly && s.Reported != nil {
		cfg = s.Reported
	}
	if s.Reported != nil && s.Configured != nil && s.Configured.PlaintextOnly && s.Reported.TransportRequired {
		s.Reason = "Native and supplied configuration disagree about transport."
		return
	}
	if cfg != nil && cfg.PlaintextOnly {
		if observation != nil && !observation.Plaintext {
			s.Reason = "Configuration and the observed encrypted connection disagree."
			return
		}
		s.Verdict, s.Reason = "PQC unsupported", "Configuration confirms this surface is plaintext-only."
		return
	}
	capable := false
	if observation != nil {
		capable = pqGroup(observation.KeyExchange)
		if observation.Plaintext {
			s.Reason = "This collector connection was plaintext. Alternate listener settings were not established."
		}
	}
	if cfg != nil {
		capable = capable || slices.ContainsFunc(cfg.EnabledGroups, pqGroup) || slices.ContainsFunc(cfg.SupportedGroups, pqGroup)
		unrecognized := func(group string) bool { return !classicalGroup(group) }
		if cfg.SupportComplete && !capable && !slices.ContainsFunc(cfg.SupportedGroups, unrecognized) &&
			!slices.ContainsFunc(cfg.EnabledGroups, unrecognized) {
			s.Verdict, s.Reason = "PQC unsupported", "Complete capability evidence lists no recognized PQ key establishment."
			return
		}
	}
	if !capable {
		return
	}
	s.Verdict, s.Reason = "PQC capable", "Evidence identifies PQ key establishment. A requirement across this surface is unverified."
	if cfg == nil || !cfg.GroupsComplete || !cfg.TransportRequired || len(cfg.EnabledGroups) == 0 ||
		slices.ContainsFunc(cfg.EnabledGroups, func(group string) bool { return !pqGroup(group) }) {
		return
	}
	if observation != nil {
		olderTLS := s.Protocol == "TLS" && observation.Version != "" &&
			!strings.EqualFold(observation.Version, "TLS 1.3") && !strings.EqualFold(observation.Version, "TLSv1.3")
		outsidePolicy := observation.KeyExchange != "" && !slices.ContainsFunc(cfg.EnabledGroups, func(group string) bool {
			return strings.EqualFold(group, observation.KeyExchange)
		})
		if observation.Plaintext || olderTLS || outsidePolicy {
			s.Reason = "A collector connection disagrees with the declared enforcement policy."
			return
		}
	}
	s.Verdict, s.Reason = "PQC enforced", "Complete configuration requires encrypted transport and permits only recognized PQ key establishment."
	if s.Protocol != "TLS" || !cfg.AuthComplete || !pqCertificateChain(cfg.Certificates) ||
		slices.ContainsFunc(cfg.EnabledGroups, func(group string) bool { return !mlkemGroup(group) }) {
		return
	}
	if observation != nil && len(observation.Certificates) > 0 &&
		(!pqCertificateChain(observation.Certificates) || !strings.EqualFold(observation.Certificates[0].SHA256, cfg.Certificates[0].SHA256)) {
		s.Reason = "PQ key establishment is required. The observed certificate evidence differs from the configured profile."
		return
	}
	s.Verdict, s.Reason = "PQC compliant", "Configuration meets the Dartex PQC v1 TLS profile for key establishment and certificate authentication."
}

func mlkemGroup(name string) bool {
	switch strings.ToLower(name) {
	case "x25519mlkem768", "secp256r1mlkem768", "secp384r1mlkem1024", "mlkem768x25519-sha256",
		"mlkem512", "mlkem768", "mlkem1024", "ml-kem-512", "ml-kem-768", "ml-kem-1024":
		return true
	}
	return false
}

func pqGroup(name string) bool {
	return mlkemGroup(name) || strings.EqualFold(name, "sntrup761x25519-sha512") ||
		strings.EqualFold(name, "sntrup761x25519-sha512@openssh.com")
}

func classicalGroup(name string) bool {
	switch strings.ToLower(name) {
	case "x25519", "x448", "p-256", "p-384", "p-521", "prime256v1", "secp256r1", "secp384r1", "secp521r1",
		"ffdhe2048", "ffdhe3072", "ffdhe4096", "ffdhe6144", "ffdhe8192",
		"curve25519-sha256", "curve25519-sha256@libssh.org", "curve448-sha512",
		"ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521",
		"diffie-hellman-group14-sha256", "diffie-hellman-group16-sha512", "diffie-hellman-group18-sha512",
		"diffie-hellman-group-exchange-sha256":
		return true
	}
	return false
}

func pqCertificateChain(certs []PQCCertificate) bool {
	if len(certs) == 0 {
		return false
	}
	for _, cert := range certs {
		if len(cert.SHA256) != 64 || !pqSignatureOID(cert.PublicKeyOID) || !pqSignatureOID(cert.SignatureOID) {
			return false
		}
	}
	return true
}

func pqSignatureOID(oid string) bool {
	prefix := "2.16.840.1.101.3.4.3."
	for _, suffix := range []string{"17", "18", "19", "20", "21", "22", "23", "24", "25", "26", "27", "28", "29", "30", "31"} {
		if oid == prefix+suffix {
			return true
		}
	}
	return false
}

func HTTPPQC(location string, state *tls.ConnectionState) PQCSurface {
	surface := PQCSurface{ID: "transport", Protocol: "TLS", Location: location}
	if state == nil {
		if strings.HasPrefix(location, "http://") {
			surface.Observed = &PQCObservation{Plaintext: true}
		}
		return surface
	}
	surface.Observed = TLSObservation(*state)
	return surface
}

func TLSObservation(state tls.ConnectionState) *PQCObservation {
	observed := &PQCObservation{Version: tls.VersionName(state.Version), Cipher: tls.CipherSuiteName(state.CipherSuite)}
	if state.CurveID != 0 {
		observed.KeyExchange = state.CurveID.String()
	}
	for _, cert := range state.PeerCertificates[:min(len(state.PeerCertificates), 16)] {
		observed.Certificates = append(observed.Certificates, certificateMetadata(cert))
	}
	return observed
}

func certificateMetadata(cert *x509.Certificate) PQCCertificate {
	var key struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}
	var signed struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}
	out := PQCCertificate{Subject: cert.Subject.String(), Issuer: cert.Issuer.String(),
		SHA256: fmt.Sprintf("%x", sha256.Sum256(cert.Raw)), PublicKey: cert.PublicKeyAlgorithm.String(),
		Signature: cert.SignatureAlgorithm.String(), NotBefore: cert.NotBefore.UTC().Format(time.RFC3339),
		NotAfter: cert.NotAfter.UTC().Format(time.RFC3339)}
	if _, err := asn1.Unmarshal(cert.RawSubjectPublicKeyInfo, &key); err == nil {
		out.PublicKeyOID = key.Algorithm.Algorithm.String()
	}
	if _, err := asn1.Unmarshal(cert.Raw, &signed); err == nil {
		out.SignatureOID = signed.Algorithm.Algorithm.String()
	}
	return out
}

// HTTP traces use the ordinary approved SDK call and do not change negotiation.
func TraceTLS(ctx context.Context) (context.Context, func() *tls.ConnectionState) {
	var mu sync.Mutex
	var observed *tls.ConnectionState
	trace := &httptrace.ClientTrace{TLSHandshakeDone: func(state tls.ConnectionState, err error) {
		if err == nil {
			mu.Lock()
			observed = &state
			mu.Unlock()
		}
	}}
	return httptrace.WithClientTrace(ctx, trace), func() *tls.ConnectionState {
		mu.Lock()
		defer mu.Unlock()
		return observed
	}
}
