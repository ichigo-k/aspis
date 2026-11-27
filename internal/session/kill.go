package session

// Kill ends owner's session: the shell inside it is closed. Used by the
// dashboard, which checks who may do this before calling.
func (m *Manager) Kill(owner, session string) error {
	if err := ValidName(session); err != nil {
		return err
	}
	_, err := m.request(owner, session, Hello{Mode: ModeKill})
	return err
}
