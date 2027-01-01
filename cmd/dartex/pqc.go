package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"slices"
	"strings"

	"dartex/internal/lab"
)

const maxPQCExport = 512 << 10

type pqcExportKey struct{ environment, instance string }
type pqcExports map[pqcExportKey][]pqcConfiguredSurface

type pqcConfiguredSurface struct {
	ID, Protocol, Location string
	Configuration          lab.PQCConfiguration
}

func (s *Server) pqcEvidence() pqcExports {
	if s.pqcEvidenceFile == "" {
		return nil
	}
	evidence, err := readPQCExports(s.pqcEvidenceFile)
	if err != nil {
		log.Print("Configured PQC evidence export is unavailable or invalid")
	}
	return evidence
}

func readPQCExports(path string) (pqcExports, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPQCExport {
		return nil, errors.New("invalid PQC export file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxPQCExport+1))
	if err != nil || len(body) > maxPQCExport {
		return nil, errors.New("invalid PQC export size")
	}
	var entries []struct {
		Environment, Instance string
		Surfaces              []pqcConfiguredSurface
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&entries) != nil || d.Decode(new(any)) != io.EOF || entries == nil || len(entries) > 200 {
		return nil, errors.New("invalid PQC export records")
	}
	out := make(pqcExports, len(entries))
	for _, entry := range entries {
		key := pqcExportKey{entry.Environment, entry.Instance}
		if !environmentID.MatchString(entry.Environment) || !validProbe(entry.Instance) || entry.Instance == "" ||
			len(entry.Surfaces) == 0 || len(entry.Surfaces) > 16 || out[key] != nil {
			return nil, errors.New("invalid PQC export scope")
		}
		ids := map[string]bool{}
		for _, surface := range entry.Surfaces {
			if ids[surface.ID] || !validPQCSurface(surface) {
				return nil, errors.New("invalid PQC surface metadata")
			}
			ids[surface.ID] = true
		}
		out[key] = entry.Surfaces
	}
	return out, nil
}

func validPQCSurface(s pqcConfiguredSurface) bool {
	c := s.Configuration
	if !validProbe(s.ID) || s.ID == "" || (s.Protocol != "TLS" && s.Protocol != "SSH" && s.Protocol != "TCP") ||
		s.Location == "" || !validEnvironmentText(s.Location, 240) || c.Source == "" || !validEnvironmentText(c.Source, 240) ||
		len(c.EnabledGroups) > 32 || len(c.SupportedGroups) > 32 || len(c.Certificates) > 16 || len(c.Settings) > 32 ||
		c.PlaintextOnly && (c.TransportRequired || len(c.EnabledGroups) > 0 || len(c.Certificates) > 0) {
		return false
	}
	for _, group := range append(slices.Clone(c.EnabledGroups), c.SupportedGroups...) {
		if group == "" || !validEnvironmentText(group, 96) {
			return false
		}
	}
	for key, value := range c.Settings {
		if !pqcSettingAllowed(key) || !validEnvironmentText(value, 4000) || strings.Contains(value, "-----BEGIN") {
			return false
		}
	}
	for _, cert := range c.Certificates {
		if cert.SHA256 != "" {
			hash, err := hex.DecodeString(cert.SHA256)
			if err != nil || len(hash) != 32 {
				return false
			}
		}
		for _, value := range []string{cert.Subject, cert.Issuer, cert.PublicKey, cert.PublicKeyOID, cert.Signature,
			cert.SignatureOID, cert.NotBefore, cert.NotAfter} {
			if !validEnvironmentText(value, 512) {
				return false
			}
		}
	}
	return true
}

func pqcSettingAllowed(key string) bool {
	switch strings.ToLower(key) {
	case "protocols", "ciphers", "cipher_suites", "signature_algorithms", "alpn", "certificate_path",
		"ssl", "ssl_protocols", "ssl_ciphers", "ssl_ecdh_curve", "ssl_groups", "ssl_tls13_ciphers",
		"ssl_min_protocol_version", "ssl_max_protocol_version", "ssl_certificate", "ssl_cert", "ssl_cert_file",
		"ssl_ca", "ssl_ca_file", "sslprotocol", "sslciphersuite", "sslcertificatefile", "sslcertificatechainfile",
		"ssl_cipher", "tls_version", "tls_versions", "tls_policy", "minimum_tls_version", "kexalgorithms", "macs",
		"hostkeyalgorithms", "hostcertificate", "require_secure_transport", "tls_security_policy", "minimum_tls",
		"version_ssl_library", "have_ssl":
		return true
	}
	return false
}

func (exports pqcExports) apply(environment, instance string, result *lab.Result) {
	for _, configured := range exports[pqcExportKey{environment, instance}] {
		index := slices.IndexFunc(result.PQC, func(surface lab.PQCSurface) bool { return surface.ID == configured.ID })
		if index < 0 {
			result.PQC = append(result.PQC, lab.PQCSurface{
				ID: configured.ID, Protocol: configured.Protocol, Location: configured.Location, Reported: &configured.Configuration,
			})
			continue
		}
		surface := &result.PQC[index]
		if surface.Protocol == "TCP" {
			surface.Protocol = configured.Protocol
		}
		if surface.Protocol == configured.Protocol {
			surface.Reported = &configured.Configuration
		}
	}
	for i := range result.PQC {
		result.PQC[i].Assess()
	}
	slices.SortFunc(result.PQC, func(a, b lab.PQCSurface) int { return strings.Compare(a.ID, b.ID) })
}
