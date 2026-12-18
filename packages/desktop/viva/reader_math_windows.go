package main

import (
	"encoding/json"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 与macOS使用相同的MathML选项，每条公式独立处理，错误不影响同批其他公式。
const mathRenderer = `
;memoDockInput = (function (values) {
    return JSON.stringify(JSON.parse(values).map(function (text) {
        if (text.length > 2048) return '';
        try {
            return katex.renderToString(text, {output:'mathml', trust:false, strict:false,
                throwOnError:true, maxSize:20, maxExpand:500});
        } catch (_) {
            return '';
        }
    }));
})(memoDockInput)`

var chakra = windows.NewLazySystemDLL("Chakra.dll")

// JSRT用返回值报告错误，GetLastError不代表本次调用的状态。
func jsOK(code, _ uintptr, _ error) bool { return code == 0 }

func renderWindowsMath(script, data []byte) []byte {
	var values []string
	if json.Unmarshal(data, &values) != nil || values == nil {
		return nil
	}
	create := chakra.NewProc("JsCreateRuntime")
	dispose := chakra.NewProc("JsDisposeRuntime")
	limit := chakra.NewProc("JsSetRuntimeMemoryLimit")
	createContext := chakra.NewProc("JsCreateContext")
	getContext := chakra.NewProc("JsGetCurrentContext")
	setContext := chakra.NewProc("JsSetCurrentContext")
	run := chakra.NewProc("JsRunScript")
	global := chakra.NewProc("JsGetGlobalObject")
	toString := chakra.NewProc("JsPointerToString")
	propertyID := chakra.NewProc("JsGetPropertyIdFromName")
	setProperty := chakra.NewProc("JsSetProperty")
	toPointer := chakra.NewProc("JsStringToPointer")
	getProperty := chakra.NewProc("JsGetProperty")
	clearException := chakra.NewProc("JsGetAndClearException")
	for _, proc := range []*windows.LazyProc{create, dispose, limit, createContext, getContext, setContext,
		run, global, toString, propertyID, setProperty, toPointer, getProperty, clearException} {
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

	// JSRT上下文绑定系统线程。批次结束前还原线程上下文，再释放运行时。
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

	// 只编译固定脚本。输入仅作为当前上下文中的UTF-16字符串，由脚本按JSON解析。
	key, _ := windows.UTF16PtrFromString("memoDockInput")
	var object, property, value, result, exception uintptr
	if !jsOK(global.Call(uintptr(unsafe.Pointer(&object)))) ||
		!jsOK(propertyID.Call(uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&property)))) ||
		!jsOK(toString.Call(uintptr(unsafe.Pointer(&input[0])), uintptr(len(input)-1), uintptr(unsafe.Pointer(&value)))) ||
		!jsOK(setProperty.Call(object, property, value, 1)) {
		return nil
	}
	// JSRT无法扫描Go堆，用当前上下文的全局属性持有输出，复制完成后再释放运行时。
	if !jsOK(run.Call(uintptr(unsafe.Pointer(source)), 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&result)))) {
		clearException.Call(uintptr(unsafe.Pointer(&exception)))
		return nil
	}
	if !jsOK(getProperty.Call(object, property, uintptr(unsafe.Pointer(&result)))) || result == 0 {
		return nil
	}
	var text *uint16
	var length uintptr
	if !jsOK(toPointer.Call(result, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&length)))) ||
		text == nil || length > 4<<20 {
		return nil
	}
	return []byte(windows.UTF16ToString(unsafe.Slice(text, length)))
}
