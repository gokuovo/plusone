package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"plusone/internal/app"
)

func main() {
	var configPath string
	var migrate bool

	flag.StringVar(&configPath, "c", "", "config file path (default: search conf/config.yaml upward)")
	flag.StringVar(&configPath, "config", "", "config file path (default: search conf/config.yaml upward)")
	flag.BoolVar(&migrate, "migrate", false, "run database migrations and exit")
	flag.Parse()

	if migrate {
		if err := app.Migrate(configPath); err != nil {
			fmt.Fprintf(os.Stderr, "数据库迁移失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("数据库迁移完成")
		return
	}

	application, err := app.New(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败: %v\n", err)
		os.Exit(1)
	}

	runErr := func() error {
		defer application.Close(context.Background())
		return application.Run(context.Background())
	}()
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "服务异常退出: %v\n", runErr)
		os.Exit(1)
	}
}
