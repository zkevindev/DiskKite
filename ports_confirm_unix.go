//go:build darwin || linux

package main

import "github.com/egoist/mygo"

func showPortConfirmation(opts mygo.MessageOptions) (bool, error) {
	answer, err := mygo.Dialog.Message(opts)
	return answer.Button == 1, err
}
