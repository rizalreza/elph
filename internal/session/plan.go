package session

import (
	"strconv"

	"elph/internal/vault"
)

const AskpassFileKey = "ELPH_ASKPASS_FILE"

type Plan struct {
	Executable   string            `json:"executable"`
	Args         []string          `json:"args"`
	Env          map[string]string `json:"env"`
	PasswordFile string            `json:"passwordFile,omitempty"`
}

type Planner struct {
	SSHPath              string
	SystemKnownHostsPath string
	StorePath            string
	AskpassExecutable    string
	PasswordDir          string
}

// Build plans a session for one VM. The credential work is shared with RemotePlan so the two
// never emit different ssh flags for the same entry.
func (p Planner) Build(entry vault.VMEntry, password string) (Plan, error) {
	auth, env, passwordFile, err := p.authArgs(entry, password)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{
		Executable:   p.SSHPath,
		Args:         append(p.baseArgs(entry), append(auth, entry.Host)...),
		Env:          env,
		PasswordFile: passwordFile,
	}
	return plan, nil
}

func (p Planner) baseArgs(entry vault.VMEntry) []string {
	return []string{
		"-o", "UserKnownHostsFile=" + p.StorePath + " " + p.SystemKnownHostsPath,
		"-o", "StrictHostKeyChecking=yes",
		"-p", strconv.Itoa(entry.Port),
		"-l", entry.Username,
	}
}

func (p Planner) authArgs(entry vault.VMEntry, password string) ([]string, map[string]string, string, error) {
	args := []string{}
	env := map[string]string{}
	passwordFile := ""
	switch entry.AuthMethod {
	case vault.AuthPassword:
		env["SSH_ASKPASS"] = p.AskpassExecutable
		env["SSH_ASKPASS_REQUIRE"] = "force"
		if password != "" {
			file, err := WritePasswordFile(p.PasswordDir, password)
			if err != nil {
				return nil, nil, "", err
			}
			passwordFile = file
			env[AskpassFileKey] = file
		}
	case vault.AuthKey:
		if entry.KeyPath != "" {
			args = append(args, "-i", entry.KeyPath, "-o", "IdentitiesOnly=yes")
		}
	}
	return args, env, passwordFile, nil
}

func (p Planner) RemotePlan(entry vault.VMEntry, password, command string) (Plan, error) {
	auth, env, passwordFile, err := p.authArgs(entry, password)
	if err != nil {
		return Plan{}, err
	}
	args := append(p.baseArgs(entry), auth...)
	args = append(args, entry.Host, command)
	return Plan{
		Executable:   p.SSHPath,
		Args:         args,
		Env:          env,
		PasswordFile: passwordFile,
	}, nil
}
