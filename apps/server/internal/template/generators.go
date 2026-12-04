package template

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Clock returns the current time. It is injectable so tests are deterministic.
type Clock func() time.Time

// UUIDSource returns a new UUID as text. It is injectable so tests are
// deterministic.
type UUIDSource func() string

// Engine renders templates. Its Clock and UUIDSource fields may be set to
// override the defaults (time.Now and a random v4 UUID); nil means default.
type Engine struct {
	Clock      Clock
	UUIDSource UUIDSource
	// Intn returns a number in [0, n). Nil means math/rand.
	Intn func(n int) int
}

// NewEngine returns an Engine with the default clock and UUID source.
func NewEngine() *Engine {
	return &Engine{Clock: time.Now, UUIDSource: defaultUUID}
}

func defaultUUID() string { return uuid.NewString() }

func (e *Engine) now() time.Time {
	if e != nil && e.Clock != nil {
		return e.Clock()
	}
	return time.Now()
}

func (e *Engine) newUUID() string {
	if e != nil && e.UUIDSource != nil {
		return e.UUIDSource()
	}
	return defaultUUID()
}

func (e *Engine) intn(n int) int {
	if e != nil && e.Intn != nil {
		return e.Intn(n)
	}
	return rand.IntN(n)
}

var fakerValues = map[string][]string{
	"name":    {"Alice Johnson", "Budi Santoso", "Carla Mendes", "Dewi Lestari", "Evan Wright", "Farah Aziz", "Gita Putri", "Hiro Tanaka"},
	"company": {"Acme Corp", "Globex", "Initech", "Umbrella Ltd", "Stark Industries", "Nusantara Digital", "Wayne Enterprises"},
	"phone":   {"+6281234567890", "+14155550123", "+442071838750", "+6285711112222", "+819012345678"},
	"email":   nil, // built from a name, see fakeEmail
}

func (e *Engine) fakeEmail() string {
	first := []string{"alice", "budi", "carla", "dewi", "evan", "farah", "gita", "hiro"}
	domains := []string{"example.com", "example.org", "mail.test"}
	return first[e.intn(len(first))] + strconv.Itoa(e.intn(1000)) + "@" + domains[e.intn(len(domains))]
}

// generate resolves the generator placeholders. ok is false when the segment
// is not a generator.
func (e *Engine) generate(seg Segment) (val string, ok bool) {
	switch seg.Kind {
	case KindRandomInt:
		if seg.Key == "" {
			return strconv.Itoa(e.intn(1_000_000)), true
		}
		lo, hi, _ := parseIntRange(seg.Key)
		return strconv.Itoa(lo + e.intn(hi-lo+1)), true
	case KindRandomBool:
		return strconv.FormatBool(e.intn(2) == 1), true
	case KindRandomPick:
		choices := strings.Split(seg.Key, "|")
		return choices[e.intn(len(choices))], true
	case KindFaker:
		if seg.Key == "email" {
			return e.fakeEmail(), true
		}
		vals := fakerValues[seg.Key]
		return vals[e.intn(len(vals))], true
	}
	switch seg.Kind {
	case KindUUID:
		return e.newUUID(), true
	case KindNow:
		return e.now().Format(time.RFC3339), true
	case KindTimestamp:
		return strconv.FormatInt(e.now().Unix(), 10), true
	}
	return "", false
}
