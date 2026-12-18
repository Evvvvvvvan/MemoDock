package main

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 与macOS使用相同的MathML选项，每条公式独立处理，错误不影响同批其他公式。
const mathRenderer = `
;(function (values) {
    return JSON.stringify(JSON.parse(values).map(function (text) {
        if (text.length > 2048) return '';
        try {
            return katex.renderToString(text, {output:'mathml', trust:false, strict:false,
                throwOnError:true, maxSize:20, maxExpand:500});
        } catch (_) {
            return '';
        }
    }));
})`

var chakra = windows.NewLazySystemDLL("Chakra.dll")

// JSRT用返回值报告错误，GetLastError不代表本次调用的状态。
func jsOK(code, _ uintptr, _ error) bool { return code == 0 }

func renderWindowsMath(script, data []byte) []byte {
	create := chakra.NewProc("JsCreateRuntime")
	dispose := chakra.NewProc("JsDisposeRuntime")
	limit := chakra.NewProc("JsSetRuntimeMemoryLimit")
	createContext := chakra.NewProc("JsCreateContext")
	getContext := chakra.NewProc("JsGetCurrentContext")
	setContext := chakra.NewProc("JsSetCurrentContext")
	run := chakra.NewProc("JsRunScript")
	global := chakra.NewProc("JsGetGlobalObject")
	toString := chakra.NewProc("JsPointerToString")
	call := chakra.NewProc("JsCallFunction")
	toPointer := chakra.NewProc("JsStringToPointer")
	addRef := chakra.NewProc("JsAddRef")
	release := chakra.NewProc("JsRelease")
	clearException := chakra.NewProc("JsGetAndClearException")
	for _, proc := range []*windows.LazyProc{create, dispose, limit, createContext, getContext, setContext,
		run, global, toString, call, toPointer, addRef, release, clearException} {
		if proc.Find() != nil {
			return nil
		}
	}
	source, err := windows.UTF16PtrFromString(string(script) + mathRenderer)
	if err != nil {
		return nil
	}
	name, _ := windows.UTF16PtrFromString("katex.min.js")
	input, err := windows.UTF16FromString(string(data))
	if err != nil {
		return nil
	}

	// JSRT上下文绑定系统线程。批次结束前解除引用、还原线程上下文，再释放运行时。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const disableBackgroundWork, disableNativeCodeGeneration, disableEval = 0x01, 0x08, 0x10
	var engine, context, previous uintptr
	if !jsOK(getContext.Call(uintptr(unsafe.Pointer(&previous)))) ||
		!jsOK(create.Call(disableBackgroundWork|disableNativeCodeGeneration|disableEval, 0, uintptr(unsafe.Pointer(&engine)))) {
		return nil
	}
	defer dispose.Call(engine)
	if !jsOK(limit.Call(engine, 64<<20)) || !jsOK(createContext.Call(engine, uintptr(unsafe.Pointer(&context)))) ||
		!jsOK(setContext.Call(context)) {
		return nil
	}
	defer setContext.Call(previous)

	// 只编译固定脚本。第一项为this，公式JSON通过第二项按UTF-16代码单元传递。
	var render, result, exception uintptr
	if !jsOK(run.Call(uintptr(unsafe.Pointer(source)), 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&render)))) {
		clearException.Call(uintptr(unsafe.Pointer(&exception)))
		return nil
	}
	// JSRT无法扫描Go堆，在跨调用使用的值上显式持有引用。
	if !jsOK(addRef.Call(render, 0)) {
		return nil
	}
	defer release.Call(render, 0)
	var args [2]uintptr
	if !jsOK(global.Call(uintptr(unsafe.Pointer(&args[0])))) ||
		!jsOK(toString.Call(uintptr(unsafe.Pointer(&input[0])), uintptr(len(input)-1), uintptr(unsafe.Pointer(&args[1])))) ||
		!jsOK(addRef.Call(args[1], 0)) {
		return nil
	}
	defer release.Call(args[1], 0)
	if !jsOK(call.Call(render, uintptr(unsafe.Pointer(&args[0])), uintptr(len(args)), uintptr(unsafe.Pointer(&result)))) {
		clearException.Call(uintptr(unsafe.Pointer(&exception)))
		return nil
	}
	if !jsOK(addRef.Call(result, 0)) {
		return nil
	}
	defer release.Call(result, 0)
	var text *uint16
	var length uintptr
	if !jsOK(toPointer.Call(result, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&length)))) ||
		text == nil || length > 4<<20 {
		return nil
	}
	return []byte(windows.UTF16ToString(unsafe.Slice(text, length)))
}
