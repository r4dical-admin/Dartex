package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"dartex/internal/lab"
)

const serviceHealthPlugin = "service-health"

// The deployment fixes the destination and protocol. API clients select an
// approved ID and cannot supply a URL, port range, credentials, or commands.
type healthTarget struct {
	ID, Name, Kind, Address, Section string
}

type healthTargetOption struct{ ID, Name string }

func loadHealthTargets(raw string) (map[string]healthTarget, error) {
	targets := map[string]healthTarget{}
	if raw == "" {
		return targets, nil
	}
	var configured []healthTarget
	if err := json.Unmarshal([]byte(raw), &configured); err != nil {
		return nil, errors.New("DARTEX_HEALTH_TARGETS must contain a JSON array of approved targets")
	}
	for _, target := range configured {
		_, duplicate := targets[target.ID]
		labelOK := targetPattern.MatchString(target.Name)
		if len(target.ID) > 48 || !environmentID.MatchString(target.ID) || !labelOK || duplicate {
			return nil, errors.New("each health target must have a unique ID and a short name")
		}
		if target.Section != "services" && target.Section != "datastores" {
			return nil, fmt.Errorf("health target %s requires a services or datastores section", target.ID)
		}
		switch target.Kind {
		case "http":
			endpoint, err := url.Parse(target.Address)
			if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Fragment != "" || endpoint.RawQuery != "" || endpoint.ForceQuery {
				return nil, fmt.Errorf("health target %s requires an HTTP URL without credentials or query parameters", target.ID)
			}
		case "tcp":
			host, port, err := net.SplitHostPort(target.Address)
			n, nerr := strconv.Atoi(port)
			if err != nil || host == "" || nerr != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("health target %s requires one host and one TCP port", target.ID)
			}
		default:
			return nil, fmt.Errorf("unknown protocol on health target %s", target.ID)
		}
		targets[target.ID] = target
	}
	return targets, nil
}

func (target healthTarget) read(ctx context.Context, asset string) (lab.Result, error) {
	if target.ID == "" {
		return lab.Result{}, errors.New("health target is no longer configured")
	}
	var summary string
	pqc := lab.PQCSurface{ID: "transport", Protocol: "TCP", Location: target.Address}
	switch target.Kind {
	case "http":
		transport := &http.Transport{DisableKeepAlives: true}
		client := http.Client{
			Transport: transport, Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.Address, nil)
		if err != nil {
			return lab.Result{}, err
		}
		response, err := client.Do(request)
		if err != nil {
			return lab.Result{}, err
		}
		response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return lab.Result{}, fmt.Errorf("health endpoint returned HTTP %d", response.StatusCode)
		}
		summary = fmt.Sprintf("HTTP %d from the approved health endpoint", response.StatusCode)
		pqc = lab.HTTPPQC(target.Address, response.TLS)
	case "tcp":
		dialer := net.Dialer{Timeout: 5 * time.Second}
		connection, err := dialer.DialContext(ctx, "tcp", target.Address)
		if err != nil {
			return lab.Result{}, err
		}
		connection.Close()
		summary = "TCP connection accepted on the approved service port"
	default:
		return lab.Result{}, errors.New("unsupported health target")
	}
	result := health(asset, summary)
	result.Proof = true
	return result.WithPQC(pqc), nil
}
