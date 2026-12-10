package herdr

import "context"

func Toggle(ctx context.Context, cli *CLI, target Target) error {
	paneID, err := Ping(target.Socket)

	if err != nil {
		return cli.OpenPane(ctx, target.Workspace, nil)
	}

	return cli.FocusPane(ctx, paneID)
}
