//go:build windows

package main

import "context"

func scanContainers(_ context.Context, _ string) (ContainerReport, []containerTicket, error) {
	return ContainerReport{ReadOnly: true, Engines: []ContainerEngine{}, Items: []ContainerItem{}}, nil, nil
}

func executeContainerClean(_ context.Context, _ containerTicket) (int64, string, bool) {
	return 0, "Windows 暂不支持通过本地套接字清理容器引擎", true
}
