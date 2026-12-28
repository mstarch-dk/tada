package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/redact"
)

// ConfirmHeader has the code with which a person confirms that a text with a
// secret is stored as it is (threats T13 and T30).
const ConfirmHeader = "Tada-Confirm-Secret"

// mostFound is how many secrets one answer names.
const mostFound = 20

// Typed is a text that somebody sent, with the name of its field for a person.
type Typed struct{ Field, Text string }

// stores says whether the text of a request can be kept. What only reads or logs
// in keeps nothing. Every other RPC counts, also one that is new.
func stores(procedure string) bool {
	action, known := rules[procedure]
	return !known || !slices.Contains([]Action{everybody, See, ReadTranscript}, action)
}

// confirmer knows whether the sender of a request has confirmed what is in it.
type confirmer struct {
	caller           Caller
	procedure, given string
	token            []byte
}

type confirmerKey struct{}

func (s *Sessions) withConfirmer(ctx context.Context, procedure string, header http.Header) context.Context {
	caller, _ := CallerFrom(ctx)
	token, _ := s.token(header)
	return context.WithValue(ctx, confirmerKey{}, confirmer{caller: caller, procedure: procedure, given: header.Get(ConfirmHeader), token: []byte(token)})
}

// code is the confirmation for one request. The token of the session is its key.
// So it counts for no other session, no restart of api makes it wrong, and nobody
// can use it to guess the secret.
func (c confirmer) code(content []byte) string {
	mac := hmac.New(sha256.New, c.token)
	_, _ = fmt.Fprintf(mac, "confirm a secret\x00%s\x00", c.procedure)
	_, _ = mac.Write(content)
	return hex.EncodeToString(mac.Sum(nil))
}

// ConfirmSecrets refuses texts with a secret of a known form, unless the person
// has confirmed exactly this content. An assistant cannot. The error says where a
// secret is and of what kind, and never the secret. The check in front of the
// handlers calls it for every request with one message. A handler of a stream
// calls it with everything that it got, before it stores something.
func ConfirmSecrets(ctx context.Context, content []byte, texts []Typed) error {
	about := &tadav1.TypedSecrets{}
	for _, t := range texts {
		for _, kind := range redact.Find(t.Text) {
			if len(about.Found) == mostFound {
				about.More++
				continue
			}
			// The name can come from an import.
			about.Found = append(about.Found, &tadav1.TypedSecret{Field: redact.Text(t.Field, nil), Kind: kind})
		}
	}
	if len(about.Found) == 0 {
		return nil
	}
	c, ok := ctx.Value(confirmerKey{}).(confirmer)
	if !ok || len(c.token) == 0 {
		return internal("ask about a secret", errors.New("a handler without the check"))
	}
	advice := "Take it out, or confirm that the text is stored as it is"
	if c.caller.Assistant != "" {
		advice = "Take it out. An assistant cannot confirm it: if it is right as it is, your person writes the text on the pages of tada, or with their own command line"
	} else {
		about.Confirmation = c.code(content)
		if hmac.Equal([]byte(c.given), []byte(about.Confirmation)) {
			return nil
		}
	}
	places := make([]string, len(about.Found))
	for i, f := range about.Found {
		places[i] = f.Field + " (" + f.Kind + ")"
	}
	where := strings.Join(places, "; ")
	if about.More > 0 {
		where += fmt.Sprintf("; and %d more", about.More)
	}
	refused := connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("this seems to have a secret in it: %s. Nothing was stored. %s", where, advice))
	detail, err := connect.NewErrorDetail(about)
	if err != nil {
		return internal("ask about a secret", err)
	}
	refused.AddDetail(detail)
	return refused
}

// confirmMessage is ConfirmSecrets for a request with one message.
func confirmMessage(ctx context.Context, message any) error {
	m, ok := message.(proto.Message)
	if !ok {
		return internal("read a request", errors.New("it is no message"))
	}
	var texts []Typed
	typed(m.ProtoReflect(), "", &texts)
	if !slices.ContainsFunc(texts, func(t Typed) bool { return len(redact.Find(t.Text)) > 0 }) {
		return nil
	}
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return internal("read a request", errors.New("it cannot be written again")) // the error could have a text
	}
	return ConfirmSecrets(ctx, content, texts)
}

// typed collects every text of a message. What is taken out of a list does not
// count: a person must be able to remove a secret. Bytes do not count either:
// they are files, which the gates judge.
func typed(m protoreflect.Message, in string, to *[]Typed) {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() { // in their order, and not at random as Range
		f := fields.Get(i)
		if !m.Has(f) || f.Name() == "remove" {
			continue
		}
		name := in
		// These say how a field changes, and nothing about where the text is.
		if !slices.Contains([]protoreflect.Name{"change", "settings", "set", "add", "append"}, f.Name()) {
			name = strings.ReplaceAll(string(f.Name()), "_", " ")
			if in != "" {
				name = in + ", " + name
			}
		}
		add := func(name string, kind protoreflect.FieldDescriptor, v protoreflect.Value) {
			switch {
			case kind.Message() != nil:
				typed(v.Message(), name, to)
			case kind.Kind() == protoreflect.StringKind:
				*to = append(*to, Typed{name, v.String()})
			}
		}
		switch value := m.Get(f); {
		case f.IsMap():
			var entries []Typed
			value.Map().Range(func(key protoreflect.MapKey, v protoreflect.Value) bool {
				before := len(*to)
				if f.MapKey().Kind() == protoreflect.StringKind {
					*to = append(*to, Typed{name, key.String()})
					add(name, f.MapValue(), v)
				} else {
					add(name+", number "+key.String(), f.MapValue(), v)
				}
				entries = append(entries, (*to)[before:]...)
				*to = (*to)[:before]
				return true
			})
			slices.SortFunc(entries, func(a, b Typed) int { return strings.Compare(a.Field, b.Field) })
			*to = append(*to, entries...)
		case f.IsList():
			for n := range value.List().Len() {
				add(fmt.Sprintf("%s, entry %d", name, n+1), f, value.List().Get(n))
			}
		default:
			add(name, f, value)
		}
	}
}

// withoutSecrets keeps a secret out of the message of an error, such as one that
// repeats what somebody typed.
func withoutSecrets(err error) error {
	if err == nil {
		return nil
	}
	refused := new(connect.Error)
	if !errors.As(err, &refused) {
		refused = connect.NewError(connect.CodeOf(err), err)
	}
	clean := redact.Text(refused.Message(), nil)
	if clean == refused.Message() {
		return err
	}
	again := connect.NewError(refused.Code(), errors.New(clean))
	for _, d := range refused.Details() {
		again.AddDetail(d)
	}
	for name, values := range refused.Meta() {
		again.Meta()[name] = values
	}
	return again
}
