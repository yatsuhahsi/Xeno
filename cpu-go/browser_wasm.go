//go:build js && wasm

package main

import "syscall/js"

func main() {
	js.Global().Set("xenoDecide", js.FuncOf(func(this js.Value, args []js.Value) any { return browserJSON(args[0].String()) }))
	select {}
}
