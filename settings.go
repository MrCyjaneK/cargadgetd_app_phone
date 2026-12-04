package main

import "github.com/mrcyjanek/cargadgetd_sdk/cfg"

func (p *Phone) settingsCount() int { return 1 }

func (p *Phone) settingsLabel(i int) string {
	if i == 0 {
		return "Microphone"
	}
	return ""
}

func (p *Phone) settingsType(i int) int {
	if i == 0 {
		return 1
	}
	return -1
}

func (p *Phone) settingsEnums(i int) string {
	if i == 0 {
		return "phone,car"
	}
	return ""
}

func (p *Phone) settingsGetEnum(i int) string {
	if i != 0 {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mic == "" {
		return "phone"
	}
	return p.mic
}

func (p *Phone) settingsSetEnum(i int, v string) int {
	if i != 0 {
		p.setErr("bad setting")
		return 1
	}
	if v != "phone" && v != "car" {
		p.setErr("microphone must be phone or car")
		return 1
	}
	if v == "car" && (p.carOK == nil || p.carOK() == 0) {
		p.setErr("Car is not available")
		return 1
	}
	if p.save != nil {
		if err := p.save(v); err != nil {
			p.setErr(err.Error())
			return 1
		}
	}
	p.mu.Lock()
	p.mic = v
	p.err = ""
	owned, _, _ := p.liveLocked()
	active, use := 0, 0
	if owned {
		active = 1
		if p.mic == "car" {
			use = 1
		}
	}
	p.mu.Unlock()
	if owned && p.audio != nil {
		p.audio(active, use)
	}
	return 0
}

func (p *Phone) settingsError() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func loadMic() (string, bool) { return cfg.OwnGet("phone", "microphone") }

func saveMic(v string) error { return cfg.OwnSet("phone", "microphone", v) }
