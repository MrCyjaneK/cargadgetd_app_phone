// Command cargadgetd-ofono places, answers, and hangs up calls. It is
// installed setgid sailfish-radio, the group oFono already allows.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/godbus/dbus/v5"
)

const ofonoModem = "/ril_0"

var (
	numberRe = regexp.MustCompile(`^\+?[0-9]{1,20}$`)
	pathRe   = regexp.MustCompile(`^/ril_[0-9]+/voicecall[0-9]+$`)
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if err := checkArgs(args); err != nil {
		return err
	}
	switch args[0] {
	case "dial":
		path, err := dial(args[1], args[2])
		if err != nil {
			return err
		}
		fmt.Println(path)
		return nil
	case "answer":
		return answer(args[1])
	default:
		return hangup(args[1])
	}
}

func checkArgs(args []string) error {
	if len(args) == 0 {
		return errors.New("usage")
	}
	switch args[0] {
	case "dial":
		if len(args) != 3 || args[2] != "default" || !numberRe.MatchString(args[1]) {
			return errors.New("bad number")
		}
	case "answer", "hangup":
		if len(args) != 2 || !pathRe.MatchString(args[1]) {
			return errors.New("bad call")
		}
	default:
		return errors.New("usage")
	}
	return nil
}

func dial(number, hide string) (string, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return "", err
	}
	var path dbus.ObjectPath
	err = conn.Object("org.ofono", ofonoModem).Call("org.ofono.VoiceCallManager.Dial", 0, number, hide).Store(&path)
	if err != nil {
		return "", err
	}
	if path == "" || !pathRe.MatchString(string(path)) {
		return "", errors.New("bad call")
	}
	return string(path), nil
}

func answer(path string) error {
	conn, err := dbus.SystemBus()
	if err != nil {
		return err
	}
	return conn.Object("org.ofono", dbus.ObjectPath(path)).Call("org.ofono.VoiceCall.Answer", 0).Store()
}

func hangup(path string) error {
	conn, err := dbus.SystemBus()
	if err != nil {
		return err
	}
	return conn.Object("org.ofono", dbus.ObjectPath(path)).Call("org.ofono.VoiceCall.Hangup", 0).Store()
}
