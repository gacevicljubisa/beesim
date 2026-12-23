// Package scenario is the format of a scenario file. A file has a shared part,
// which this package reads and checks: the Bee versions, the network, the
// settings of the model and the seeds. It also has one section with the name
// of its simulator, which only the simulator reads (DecodeSection).
//
// validate.go has the checks. A simulator can use IsShare and IsHex for the
// checks of its own section.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Candidate is the name of the Bee version that the simulator is built with.
const Candidate = "candidate"

// CreditMode says how the nodes give credit to each other.
type CreditMode string

const (
	CreditOff        CreditMode = "off"        // no limit
	CreditDiscrete   CreditMode = "discrete"   // as in Bee: one refresh per second per pair of nodes
	CreditContinuous CreditMode = "continuous" // the debt goes down all the time
)

// FaultKind says why a node cannot forward.
type FaultKind string

const (
	FaultWarmup       FaultKind = "warmup"        // the node reports that it is not stabilized
	FaultNoPeers      FaultKind = "no-peers"      // the node has no peers
	FaultMissingPeers FaultKind = "missing-peers" // the node misses a share of its peers
)

// RadiusTransition says when the origin changes its radius in a network that
// moves to a new radius. Empty: the network does not move.
type RadiusTransition string

const (
	TransitionEarly RadiusTransition = "early"
	TransitionLate  RadiusTransition = "late"
)

// Scenario is the shared part of a scenario file, and the section of the
// simulator as it is in the file.
type Scenario struct {
	// Simulator is the folder of the simulator that runs the scenario.
	Simulator string `yaml:"simulator"`
	// About says in one line what the scenario is for.
	About   string  `yaml:"about"`
	Bee     Bee     `yaml:"bee"`
	Network Network `yaml:"network"`
	Model   Model   `yaml:"model"`
	// Seeds: the scenario runs once for each seed. A seed fixes the
	// addresses and the peer tables. Which streams stall or reset can differ
	// between two runs with the same seed. Default [1].
	Seeds []int64 `yaml:"seeds"`
	// Sections has every other key of the file. A valid file has one: the
	// section of its simulator.
	Sections map[string]yaml.Node `yaml:",inline"`
}

// Bee names the code of the nodes. A reference is a tag, a commit or a branch
// of github.com/ethersphere/bee, or the path of a local checkout.
type Bee struct {
	// Candidate is the Bee module the simulator is built with.
	Candidate string `yaml:"candidate"`
	// Other maps a name to a reference. The Bee packages of the simulator are
	// copied into .build/ for each one, so nodes of all versions run in one
	// network.
	Other map[string]string `yaml:"other"`
}

// Network is the model network.
type Network struct {
	// Radius is the storage radius of the network.
	Radius     uint8       `yaml:"radius"`
	NodeGroups []NodeGroup `yaml:"node-groups"`
	// RadiusTransition moves the network from radius-1 to the radius during
	// the run. Every node at the radius of the network changes at its own
	// time between 8 s and 28 s. The value says when the origin changes:
	// "early" or "late".
	RadiusTransition RadiusTransition `yaml:"radius-transition"`
}

// NodeGroup is a number of full nodes of one kind.
type NodeGroup struct {
	Name  string `yaml:"name"`
	Count int    `yaml:"count"`
	// Version is "candidate" or a name of bee.other.
	Version string `yaml:"version"`
	// Reachable says how the peers of a node see it. Default true.
	Reachable *bool `yaml:"reachable"`
	// Public says how the node sees itself. Default: the same as Reachable.
	Public *bool `yaml:"public"`
	// Radius of the nodes. Default: the radius of the network.
	Radius *uint8 `yaml:"radius"`
	// ExtraLatency is added to every link of a node.
	ExtraLatency time.Duration `yaml:"extra-latency"`
	// StallShare is the share of the streams to a node that get no answer.
	StallShare float64 `yaml:"stall-share"`
	// Fault makes the nodes unable to forward for a time.
	Fault *Fault `yaml:"fault"`
}

// Fault is a time in which a node cannot forward.
type Fault struct {
	// Kind is "warmup" (the node gives an error for every chunk outside of
	// its neighborhood), "no-peers" or "missing-peers".
	Kind FaultKind `yaml:"kind"`
	// Until is the end of the fault in network time. Default: the whole run.
	Until time.Duration `yaml:"until"`
	// MissingShare is the share of its peers that a node of kind
	// "missing-peers" does not have. Default 0.5.
	MissingShare float64 `yaml:"missing-share"`
}

// Model is the settings of the model.
type Model struct {
	// Credit is "off", "discrete" (pseudosettle as in Bee: one refresh per
	// second per pair of nodes) or "continuous". Default "off".
	Credit CreditMode `yaml:"credit"`
	// CreditThreshold is the payment threshold. Default 13,500,000.
	CreditThreshold float64 `yaml:"credit-threshold"`
	// CreditRefreshRate is the refresh per second. Default 4,500,000.
	CreditRefreshRate float64 `yaml:"credit-refresh-rate"`
	// HealthyShare is the share of its peers that a node sees as healthy. Default 0.32.
	HealthyShare float64 `yaml:"healthy-share"`
	// UnhealthyLatency is added to a link when the sender sees the receiver
	// as not healthy.
	UnhealthyLatency time.Duration `yaml:"unhealthy-latency"`
	// StreamResetShare is the share of the streams that end with an error.
	StreamResetShare float64 `yaml:"stream-reset-share"`
	// DeadNeighborhoodShare is the share of the neighborhoods whose nodes
	// answer no stream. DeadPrefix does the same for the nodes whose overlay
	// address starts with this hex prefix.
	DeadNeighborhoodShare float64 `yaml:"dead-neighborhood-share"`
	DeadPrefix            string  `yaml:"dead-prefix"`
}

// LoadFile reads a scenario file and checks its shared part. It keeps the
// section of the simulator without a look at its fields; a file without the
// section is not an error here.
func LoadFile(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, err := parse(b)
	if err != nil {
		return nil, fmt.Errorf("scenario %s: %w", path, err)
	}
	return s, nil
}

func parse(b []byte) (*Scenario, error) {
	// first, because the strict decode has only a general error for old keys
	if err := checkOldFormat(b); err != nil {
		return nil, err
	}
	var s Scenario
	if err := decodeStrict(b, &s); err != nil {
		return nil, err
	}
	s.applyDefaults()
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// applyDefaults sets the default values of the fields that the file leaves out.
func (s *Scenario) applyDefaults() {
	for _, g := range s.Network.NodeGroups {
		if g.Fault != nil && g.Fault.MissingShare == 0 {
			g.Fault.MissingShare = 0.5
		}
	}
	m := &s.Model
	if m.Credit == "" {
		m.Credit = CreditOff
	}
	if m.CreditThreshold == 0 {
		m.CreditThreshold = 13_500_000
	}
	if m.CreditRefreshRate == 0 {
		m.CreditRefreshRate = 4_500_000
	}
	if m.HealthyShare == 0 {
		m.HealthyShare = 0.32
	}
	if len(s.Seeds) == 0 {
		s.Seeds = []int64{1}
	}
}

// checkOldFormat reports the keys of the format before the sections. Only
// pushsync scenarios were written in it.
func checkOldFormat(b []byte) error {
	var file struct {
		Simulator string `yaml:"simulator"`
		Network   struct {
			Origin yaml.Node `yaml:"origin"`
		} `yaml:"network"`
		Load yaml.Node `yaml:"load"`
		Stop yaml.Node `yaml:"stop"`
	}
	// the strict decode reports what is wrong with the file
	_ = yaml.Unmarshal(b, &file)
	if file.Simulator != "pushsync" {
		return nil
	}
	var old []string
	if !file.Network.Origin.IsZero() {
		old = append(old, "network.origin")
	}
	if !file.Load.IsZero() {
		old = append(old, "load")
	}
	if !file.Stop.IsZero() {
		old = append(old, "stop")
	}
	if len(old) == 0 {
		return nil
	}
	return fmt.Errorf("old format: move %s into a section \"pushsync:\" (as origin, load and stop)", strings.Join(old, ", "))
}

// decodeStrict reads YAML into v. An unknown field is an error.
func decodeStrict(b []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(v)
}

// DecodeSection reads the section of the simulator into v. An unknown
// field is an error. A file without the section is an error.
func (s *Scenario) DecodeSection(v any) error {
	section, ok := s.Sections[s.Simulator]
	if !ok {
		return fmt.Errorf("the section \"%s:\" is missing", s.Simulator)
	}
	// a yaml.Node has no strict decode of its own
	b, err := yaml.Marshal(&section)
	if err != nil {
		return fmt.Errorf("%s: %w", s.Simulator, err)
	}
	// a section without fields has nothing to decode: v stays as it is
	if err := decodeStrict(b, v); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w", s.Simulator, withoutLines(err))
	}
	return nil
}

var lineNumber = regexp.MustCompile(`^line \d+: `)

// withoutLines removes the line numbers from a decode error of a section:
// they count from the start of the section, not of the file.
func withoutLines(err error) error {
	var typeErr *yaml.TypeError
	if !errors.As(err, &typeErr) {
		return err
	}
	problems := make([]string, len(typeErr.Errors))
	for i, problem := range typeErr.Errors {
		problems[i] = lineNumber.ReplaceAllString(problem, "")
	}
	return errors.New(strings.Join(problems, "; "))
}

// Name is the name of a scenario: its file name without the extension.
func Name(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// Nodes is the number of full nodes of the network.
func (s *Scenario) Nodes() int {
	n := 0
	for _, g := range s.Network.NodeGroups {
		n += g.Count
	}
	return n
}

// HasVersion reports whether name is "candidate" or a name of bee.other.
func (s *Scenario) HasVersion(name string) bool {
	_, ok := s.Bee.Other[name]
	return ok || name == Candidate
}
