package emulate

import (
	"fmt"
	"strconv"
	"strings"
)

type Options struct {
	Config, Workspace, Arch, Kernel, RootFS, Memory, CPU, SMP, Append string
	Share, QEMU                                                       string
	KVM, GDB, NoNetwork, Apply                                        bool
	Forwards, Extras                                                  []string
}

func defaults() Options {
	return Options{Arch: "x86_64", Memory: "2G", CPU: "max", SMP: "2", Append: "console=ttyS0 nokaslr panic=-1 oops=panic", Forwards: []string{"10022:22"}}
}

func Parse(args []string) (Options, error) {
	o := defaults()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", arg)
			}
			i++
			return args[i], nil
		}
		var v string
		var err error
		switch arg {
		case "--config":
			v, err = value()
			o.Config = v
		case "--workspace":
			v, err = value()
			o.Workspace = v
		case "--arch":
			v, err = value()
			o.Arch = v
		case "--kernel":
			v, err = value()
			o.Kernel = v
		case "--rootfs":
			v, err = value()
			o.RootFS = v
		case "--memory":
			v, err = value()
			o.Memory = v
		case "--cpu":
			v, err = value()
			o.CPU = v
		case "--smp":
			v, err = value()
			o.SMP = v
		case "--append":
			v, err = value()
			o.Append = v
		case "--share":
			v, err = value()
			o.Share = v
		case "--qemu":
			v, err = value()
			o.QEMU = v
		case "--forward":
			v, err = value()
			if err == nil {
				o.Forwards = append(o.Forwards, v)
			}
		case "--extra":
			v, err = value()
			if err == nil {
				o.Extras = append(o.Extras, v)
			}
		case "--kvm":
			o.KVM = true
		case "--gdb":
			o.GDB = true
		case "--no-network":
			o.NoNetwork = true
		case "--apply":
			o.Apply = true
		default:
			return o, fmt.Errorf("unknown option: %s", arg)
		}
		if err != nil {
			return o, err
		}
	}
	if o.Arch != "x86_64" && o.Arch != "arm64" {
		return o, fmt.Errorf("unsupported architecture: %s", o.Arch)
	}
	if _, err := strconv.Atoi(o.SMP); err != nil {
		return o, fmt.Errorf("invalid --smp value: %s", o.SMP)
	}
	for _, f := range o.Forwards {
		p := strings.Split(f, ":")
		if len(p) != 2 {
			return o, fmt.Errorf("invalid port forward %q; use host:guest", f)
		}
		for _, n := range p {
			port, e := strconv.Atoi(n)
			if e != nil || port < 1 || port > 65535 {
				return o, fmt.Errorf("invalid port forward: %s", f)
			}
		}
	}
	return o, nil
}
