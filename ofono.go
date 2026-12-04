package main

import (
	"bytes"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

const ofonoHelper = "/usr/lib/cargadgetd/cargadgetd-ofono"

const ofonoModem = "/ril_0"

type ofonoBus struct {
	conn *dbus.Conn
}

func newOfono() (*ofonoBus, error) {
	c, err := dbus.SystemBus()
	if err != nil {
		return nil, err
	}
	return &ofonoBus{conn: c}, nil
}

func (o *ofonoBus) Dial(number, hide string) (string, error) {
	return helperOut("dial", number, hide)
}

func (o *ofonoBus) Answer(path string) error {
	_, err := helperOut("answer", path)
	return err
}

func (o *ofonoBus) Hangup(path string) error {
	_, err := helperOut("hangup", path)
	return err
}

func helperOut(args ...string) (string, error) {
	cmd := exec.Command(ofonoHelper, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errString(msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (o *ofonoBus) List() ([]Call, error) {
	var rows []struct {
		Path  dbus.ObjectPath
		Props map[string]dbus.Variant
	}
	err := o.conn.Object("org.ofono", ofonoModem).Call("org.ofono.VoiceCallManager.GetCalls", 0).Store(&rows)
	if err != nil {
		return nil, err
	}
	out := make([]Call, 0, len(rows))
	for _, row := range rows {
		out = append(out, callFromProps(string(row.Path), row.Props))
	}
	return out, nil
}

func (o *ofonoBus) Watch(fn func(Event)) error {
	if err := o.conn.AddMatchSignal(dbus.WithMatchPathNamespace(ofonoModem)); err != nil {
		return err
	}
	ch := make(chan *dbus.Signal, 32)
	o.conn.Signal(ch)
	go func() {
		for sig := range ch {
			ev, ok := eventFromSignal(sig)
			if ok {
				fn(ev)
			}
		}
	}()
	return nil
}

func callFromProps(path string, props map[string]dbus.Variant) Call {
	c := Call{Path: path}
	if props == nil {
		return c
	}
	if v, ok := props["State"]; ok {
		c.State, _ = v.Value().(string)
	}
	if v, ok := props["LineIdentification"]; ok {
		c.Number, _ = v.Value().(string)
	}
	return c
}

func eventFromSignal(sig *dbus.Signal) (Event, bool) {
	if sig == nil {
		return Event{}, false
	}
	switch sig.Name {
	case "org.ofono.VoiceCallManager.CallAdded":
		if len(sig.Body) < 2 {
			return Event{}, false
		}
		path, _ := sig.Body[0].(dbus.ObjectPath)
		props, _ := sig.Body[1].(map[string]dbus.Variant)
		return Event{Kind: "add", Call: callFromProps(string(path), props)}, path != ""
	case "org.ofono.VoiceCallManager.CallRemoved":
		if len(sig.Body) < 1 {
			return Event{}, false
		}
		path, _ := sig.Body[0].(dbus.ObjectPath)
		return Event{Kind: "del", Call: Call{Path: string(path)}}, path != ""
	case "org.ofono.VoiceCall.PropertyChanged":
		if len(sig.Body) < 2 {
			return Event{}, false
		}
		name, _ := sig.Body[0].(string)
		val, _ := sig.Body[1].(dbus.Variant)
		c := Call{Path: string(sig.Path)}
		switch name {
		case "State":
			c.State, _ = val.Value().(string)
		case "LineIdentification":
			c.Number, _ = val.Value().(string)
		default:
			return Event{}, false
		}
		return Event{Kind: "state", Call: c}, c.Path != ""
	default:
		return Event{}, false
	}
}

type errString string

func (e errString) Error() string { return string(e) }
