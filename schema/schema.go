package schema

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Names of well-known messages and the service.
const (
	Package        = "sc.game.telemetry.v1"
	ServiceName    = Package + ".GameTelemetryService"
	StreamRequest  = Package + ".TelemetryStreamRequest"
	StreamResponse = Package + ".TelemetryStreamResponse"
)

// Schema is a validated telemetry descriptor set.
type Schema struct {
	Set   *descriptorpb.FileDescriptorSet
	Files *protoregistry.Files
	// Hash is the hex sha256 of the deterministic marshal of Set. Metric
	// mappings are keyed by it.
	Hash string
}

// New validates set and builds a Schema.
func New(set *descriptorpb.FileDescriptorSet) (*Schema, error) {
	files, err := protodesc.NewFiles(set)
	if err != nil {
		return nil, fmt.Errorf("schema: invalid descriptor set: %w", err)
	}
	b, err := Marshal(set)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return &Schema{Set: set, Files: files, Hash: hex.EncodeToString(sum[:])}, nil
}

// Parse decodes a serialized FileDescriptorSet (.binpb) into a Schema.
func Parse(binpb []byte) (*Schema, error) {
	set := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(binpb, set); err != nil {
		return nil, fmt.Errorf("schema: decode descriptor set: %w", err)
	}
	return New(set)
}

// Marshal serializes set deterministically.
func Marshal(set *descriptorpb.FileDescriptorSet) ([]byte, error) {
	return proto.MarshalOptions{Deterministic: true}.Marshal(set)
}

// Message returns the descriptor of a message by full name.
func (s *Schema) Message(fullName string) (protoreflect.MessageDescriptor, error) {
	d, err := s.Files.FindDescriptorByName(protoreflect.FullName(fullName))
	if err != nil {
		return nil, err
	}
	md, ok := d.(protoreflect.MessageDescriptor)
	if !ok {
		return nil, fmt.Errorf("schema: %s is not a message", fullName)
	}
	return md, nil
}

// Service returns the GameTelemetryService descriptor.
func (s *Schema) Service() (protoreflect.ServiceDescriptor, error) {
	d, err := s.Files.FindDescriptorByName(ServiceName)
	if err != nil {
		return nil, err
	}
	sd, ok := d.(protoreflect.ServiceDescriptor)
	if !ok {
		return nil, fmt.Errorf("schema: %s is not a service", ServiceName)
	}
	return sd, nil
}

// HasMethod reports whether the service has the named RPC
// (e.g. "TriggerGameAction", which only exists from 5.0).
func (s *Schema) HasMethod(name string) bool {
	sd, err := s.Service()
	if err != nil {
		return false
	}
	return sd.Methods().ByName(protoreflect.Name(name)) != nil
}
