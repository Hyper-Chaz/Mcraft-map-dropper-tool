package main

import (
	"net"
	"strings"

	"github.com/df-mc/go-nethernet"
	"github.com/pion/ice/v5"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v5"
	"github.com/wlynxg/anet"
)

// setAndroidLevel tells the interface lookup which Android it is on. Since Android 11 apps may not list network
// interfaces the usual way, and without this the library doesn't know to use its other method.
func setAndroidLevel(api int) {
	if api >= 30 {
		anet.SetAndroidVersion(uint(api - 19)) // API 30 is Android 11; only "11 or later" matters here
	}
}

// phoneNet is the ordinary network, with a second way of finding the phone's own address.
type phoneNet struct {
	*stdnet.Net
	found []*transport.Interface
}

func newPhoneNet() transport.Net {
	n, err := stdnet.NewNet()
	if n == nil {
		n = &stdnet.Net{}
	}
	p := &phoneNet{Net: n}
	if err == nil {
		p.found, _ = n.Interfaces()
	}
	if !p.usable() {
		// Ask which address the phone would send from. Nothing is actually sent.
		if c, err := net.Dial("udp4", "192.168.255.254:9"); err == nil {
			if a, ok := c.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsLoopback() && !a.IP.IsUnspecified() {
				i := transport.NewInterface(net.Interface{Index: 1, MTU: 1500, Name: "wlan0", Flags: net.FlagUp | net.FlagBroadcast | net.FlagMulticast | net.FlagRunning})
				i.AddAddress(&net.IPNet{IP: a.IP, Mask: net.CIDRMask(24, 32)})
				p.found = append(p.found, i)
			}
			c.Close()
		}
	}
	return p
}

func (p *phoneNet) usable() bool {
	for _, i := range p.found {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || !homeInterface(i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				return true
			}
		}
	}
	return false
}

func (p *phoneNet) Interfaces() ([]*transport.Interface, error) { return p.found, nil }
func (p *phoneNet) UpdateInterfaces() error                     { return nil }

// homeInterface leaves out mobile data and VPNs, which can't reach a console at home.
func homeInterface(name string) bool {
	for _, x := range []string{"rmnet", "ccmni", "pdp", "tun", "ppp", "ipsec", "dummy", "v4-", "clat"} {
		if strings.HasPrefix(name, x) {
			return false
		}
	}
	return true
}

func rtcAPI() *webrtc.API {
	s := nethernet.NewSettingEngine()
	s.SetNet(newPhoneNet())
	s.SetInterfaceFilter(homeInterface)
	s.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled) // consoles give plain addresses
	return webrtc.NewAPI(webrtc.WithSettingEngine(s))
}
