package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

var credentialNames = map[string]string{
	"navidrome": "DJ_MORSECODE_NAVIDROME_API_KEY",
	"jellyfin":  "DJ_MORSECODE_JELLYFIN_PASSWORD",
	"lastfm":    "LASTFM_API_KEY",
	"apple":     "DJ_MORSECODE_APPLE_MUSIC_DEVELOPER_TOKEN",
	"broadcast": broadcastPasswordEnv,
}

func credentialCommand(platform, name string, write bool) (string, []string) {
	switch platform {
	case "darwin":
		if write {
			return "security", []string{"add-generic-password", "-U", "-s", "dj-morsecode", "-a", name, "-w"}
		}
		return "security", []string{"find-generic-password", "-s", "dj-morsecode", "-a", name, "-w"}
	case "linux":
		if write {
			return "secret-tool", []string{"store", "--label=DJ MorseCode " + name, "application", "dj-morsecode", "account", name}
		}
		return "secret-tool", []string{"lookup", "application", "dj-morsecode", "account", name}
	default:
		return "", nil
	}
}

func keyringCredential(name string) string {
	program, args := credentialCommand(runtime.GOOS, name, false)
	if program == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, program, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(data), "\r\n")
}

var keyringFailures = struct {
	sync.Mutex
	until map[string]time.Time
}{until: make(map[string]time.Time)}

func keyringLookup(name string, now time.Time, read func(string) string) string {
	keyringFailures.Lock()
	defer keyringFailures.Unlock()
	if now.Before(keyringFailures.until[name]) {
		return ""
	}
	value := read(name)
	if value == "" {
		keyringFailures.until[name] = now.Add(time.Minute)
	}
	return value
}

func providerCredential(name string) string {
	key := credentialNames[name]
	if key == "" {
		return ""
	}
	if value := os.Getenv(key); value != "" {
		return value
	}
	if os.Getenv("DJ_MORSECODE_USE_KEYRING") != "1" {
		return ""
	}
	return keyringLookup(name, time.Now(), keyringCredential)
}

func storeProviderCredential(name string, in io.Reader, out io.Writer) error {
	if credentialNames[name] == "" {
		return fmt.Errorf("choose navidrome, jellyfin, lastfm, apple, or broadcast")
	}
	program, args := credentialCommand(runtime.GOOS, name, true)
	if program == "" {
		return fmt.Errorf("the OS credential store is unsupported on this platform")
	}
	if _, err := exec.LookPath(program); err != nil {
		return fmt.Errorf("install or enable %s to use the OS credential store", program)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
	fmt.Fprintln(out, "Enter the credential at the system prompt. Set DJ_MORSECODE_USE_KEYRING=1 to use it at launch.")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the OS credential store could not save the credential")
	}
	clearCredentialFailure(name)
	return nil
}

func clearCredentialFailure(name string) {
	keyringFailures.Lock()
	defer keyringFailures.Unlock()
	delete(keyringFailures.until, name)
}

func credentialRemoveCommand(platform, name string) (string, []string) {
	switch platform {
	case "darwin":
		return "security", []string{"delete-generic-password", "-s", "dj-morsecode", "-a", name}
	case "linux":
		return "secret-tool", []string{"clear", "application", "dj-morsecode", "account", name}
	default:
		return "", nil
	}
}

func removeProviderCredential(name string, in io.Reader, out io.Writer) error {
	if credentialNames[name] == "" {
		return fmt.Errorf("unknown credential provider")
	}
	program, args := credentialRemoveCommand(runtime.GOOS, name)
	if program == "" {
		return fmt.Errorf("the OS credential store is unsupported on this platform")
	}
	fmt.Fprintf(out, "Remove the saved %q credential from the OS store?\n", name)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, program, args...).Run(); err != nil {
		return fmt.Errorf("the OS credential store could not remove the credential")
	}
	clearCredentialFailure(name)
	_, err = fmt.Fprintln(out, "Stored credential removed.")
	return err
}

func reportCredentialSources(out io.Writer) {
	for _, name := range slices.Sorted(maps.Keys(credentialNames)) {
		key := credentialNames[name]
		status := "unset"
		switch {
		case os.Getenv(key) != "":
			status = "environment (" + key + ")"
		case os.Getenv("DJ_MORSECODE_USE_KEYRING") == "1":
			program, _ := credentialCommand(runtime.GOOS, name, false)
			status = "keyring requested; helper unavailable"
			if program != "" {
				if _, err := exec.LookPath(program); err == nil {
					status = "keyring lookup enabled"
				}
			}
		}
		fmt.Fprintf(out, "%s · %s\n", name, status)
	}
}
