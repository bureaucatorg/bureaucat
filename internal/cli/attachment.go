package cli

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"bureaucat/internal/assistant"
)

// attachmentCommand downloads a task or comment attachment, any file type.
func attachmentCommand() *cli.Command {
	t := assistant.AttachmentTool()
	flags := []cli.Flag{&cli.StringFlag{
		Name:    "output",
		Aliases: []string{"o"},
		Usage:   "File to write, or - for stdout (default: the attachment's name in the current directory). Never overwrites a file",
	}}
	for _, p := range t.Params {
		flags = append(flags, paramFlag(p))
	}
	return &cli.Command{
		Name:  kebab(t.Name),
		Usage: "Download a file attached to a task or to one of its comments. Get its id from list-task-attachments or list-comment-attachments.",
		Flags: flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := toolArgs(cmd, t.Params)
			if err != nil {
				return err
			}
			target, err := assistant.AttachmentListTarget(args)
			if err != nil {
				return err
			}
			client, err := NewClientFromEnv()
			if err != nil {
				return err
			}
			list, err := client.Send(http.MethodGet, target, nil)
			if err != nil {
				return err
			}
			a, err := assistant.FindAttachment(list, args)
			if err != nil {
				return err
			}
			data, err := client.Send(http.MethodGet, "/api/v1/uploads/"+a.UploadID.String(), nil)
			if err != nil {
				return err
			}

			output := cmd.String("output")
			if output == "-" {
				_, err := os.Stdout.Write(data)
				return err
			}
			if output == "" {
				output = localFilename(a.Filename)
			}
			if err := writeNewFile(output, data); err != nil {
				return err
			}
			return PrintJSON(map[string]any{
				"path":       output,
				"filename":   a.Filename,
				"mime_type":  a.MimeType,
				"size_bytes": len(data),
			})
		},
	}
}

// localFilename keeps an uploader-chosen name inside the current directory and never hidden.
func localFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimLeft(name, "./")
	if name == "" {
		return "attachment"
	}
	return name
}

func writeNewFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
