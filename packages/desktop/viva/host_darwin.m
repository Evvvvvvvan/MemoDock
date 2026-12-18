#import <Cocoa/Cocoa.h>
#import <JavaScriptCore/JavaScriptCore.h>
#import <ServiceManagement/ServiceManagement.h>
#import "host_darwin.h"

extern void MDAction(int tag);

@interface MDMenuTarget : NSObject
@end

@implementation MDMenuTarget
- (void)perform:(NSMenuItem *)item {
    MDAction((int)item.tag);
}
@end

static void addCommand(NSMenu *menu, NSString *title, NSString *key, NSInteger tag) {
    static MDMenuTarget *target;
    if (!target) target = [[MDMenuTarget alloc] init];
    NSMenuItem *item = [menu addItemWithTitle:title action:@selector(perform:) keyEquivalent:key];
    item.target = target;
    item.tag = tag;
    if (tag == 11) item.keyEquivalentModifierMask = 0;
    if (tag == 3) item.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
}

static NSMenu *insertMenu(NSString *title, NSInteger index) {
    NSMenuItem *item = [NSApp.mainMenu insertItemWithTitle:title action:nil keyEquivalent:@"" atIndex:index];
    item.submenu = [[[NSMenu alloc] initWithTitle:title] autorelease];
    return item.submenu;
}

void MDMenuInstall(int english) {
    NSMenu *app = [NSApp.mainMenu itemAtIndex:0].submenu;
    [app insertItemWithTitle:english ? @"About MemoDock" : @"关于MemoDock" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@"" atIndex:0];
    [app insertItem:[NSMenuItem separatorItem] atIndex:1];
    NSMenu *nav = insertMenu(english ? @"Navigate" : @"导航", 1);
    addCommand(nav, english ? @"All Chats" : @"全部对话", @"1", 1);
    addCommand(nav, english ? @"Command Palette…" : @"快速命令搜索…", @"k", 2);
    addCommand(nav, english ? @"Sync Local Agents Now" : @"立即同步本地Agent", @"s", 3);
    addCommand(nav, english ? @"Settings & Data…" : @"数据与设置…", @",", 4);
    addCommand(nav, english ? @"Find in Chat…" : @"在对话内查找…", @"f", 10);
    addCommand(nav, english ? @"Back" : @"返回", @"\e", 11);
    [nav addItem:[NSMenuItem separatorItem]];
    [nav addItemWithTitle:english ? @"Close Window" : @"关闭窗口" action:@selector(performClose:) keyEquivalent:@"w"];

    NSMenu *edit = insertMenu(english ? @"Edit" : @"编辑", 2);
    [edit addItemWithTitle:english ? @"Undo" : @"撤销" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:english ? @"Redo" : @"重做" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:[NSMenuItem separatorItem]];
    [edit addItemWithTitle:english ? @"Cut" : @"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:english ? @"Copy" : @"拷贝" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:english ? @"Paste" : @"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:english ? @"Select All" : @"全选" action:@selector(selectAll:) keyEquivalent:@"a"];

    NSMenu *view = insertMenu(english ? @"View" : @"视图", 3);
    addCommand(view, english ? @"Refresh" : @"刷新", @"r", 5);
    addCommand(view, english ? @"Actual Size" : @"实际大小", @"0", 6);
    addCommand(view, english ? @"Zoom In" : @"放大", @"=", 7);
    addCommand(view, english ? @"Zoom Out" : @"缩小", @"-", 8);

    [[NSNotificationCenter defaultCenter] addObserverForName:NSWindowDidBecomeKeyNotification
        object:nil queue:nil usingBlock:^(NSNotification *note) {
            if ([[note.object title] isEqualToString:@"MemoDock"]) MDAction(9);
        }];
}

// 只在遇到公式时创建数学排版环境。输入作为参数传递，不执行对话里的脚本。
char *MDMath(const char *path, const char *json) {
    @autoreleasepool {
        static JSContext *context;
        if (!context) {
            NSString *source = [NSString stringWithContentsOfFile:[NSString stringWithUTF8String:path]
                encoding:NSUTF8StringEncoding error:nil];
            if (!source) return NULL;
            NSBundle *runtime = [NSBundle bundleWithPath:@"/System/Library/Frameworks/JavaScriptCore.framework"];
            if (![runtime load]) return NULL;
            context = [[NSClassFromString(@"JSContext") alloc] init];
            [context evaluateScript:source];
            [context evaluateScript:@"function render(values) { return JSON.stringify(JSON.parse(values).map(function (text) {"
                "if (text.length > 2048) return ''; try {return katex.renderToString(text, {output:'mathml', trust:false,"
                "strict:false, throwOnError:true, maxSize:20, maxExpand:500})} catch (_) {return ''}})) }"];
        }
        JSValue *result = [context[@"render"] callWithArguments:@[[NSString stringWithUTF8String:json]]];
        if (!result || !result.isString) return NULL;
        return strdup(result.toString.UTF8String);
    }
}

void MDAlert(const char *message) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *a = [[[NSAlert alloc] init] autorelease];
        a.messageText = @"MemoDock";
        a.informativeText = [NSString stringWithUTF8String:message];
        [a runModal];
    }
}

int MDLogin(int enabled) {
    SMAppService *service = [SMAppService mainAppService];
    NSError *error = nil;
    if (enabled >= 0 && (service.status == SMAppServiceStatusEnabled) != enabled) {
        if (enabled) [service registerAndReturnError:&error];
        else [service unregisterAndReturnError:&error];
        if (error) return -1;
    }
    return service.status == SMAppServiceStatusEnabled;
}

int MDOpen(const char *path, int external) {
    NSString *value = [NSString stringWithUTF8String:path];
    NSURL *url = external ? [NSURL URLWithString:value] : [NSURL fileURLWithPath:value];
    if (!url) return 0;
    // 文档使用默认阅读器。程序、脚本和未知类型只在访达定位，避免启动不可信附件。
    if (!external) {
        NSURL *target = url.URLByResolvingSymlinksInPath;
        NSArray *documents = @[@"pdf", @"txt", @"md", @"rtf", @"doc", @"docx", @"xls", @"xlsx",
                               @"ppt", @"pptx", @"csv", @"json", @"png", @"jpg", @"jpeg", @"webp",
                               @"mp3", @"wav", @"mp4", @"mov"];
        BOOL directory = target.hasDirectoryPath && ![NSWorkspace.sharedWorkspace isFilePackageAtPath:target.path];
        BOOL document = [documents containsObject:target.pathExtension.lowercaseString] &&
                        ![NSFileManager.defaultManager isExecutableFileAtPath:target.path];
        if (directory || document) return [NSWorkspace.sharedWorkspace openURL:target];
        [[NSWorkspace sharedWorkspace] activateFileViewerSelectingURLs:@[url]];
        return 1;
    }
    return [[NSWorkspace sharedWorkspace] openURL:url];
}

int MDCopy(const char *text) {
    NSPasteboard *board = [NSPasteboard generalPasteboard];
    [board clearContents];
    return [board setString:[NSString stringWithUTF8String:text] forType:NSPasteboardTypeString];
}

void MDRaise(int pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if ([app.bundleIdentifier isEqualToString:[NSBundle mainBundle].bundleIdentifier])
            [app activateWithOptions:NSApplicationActivateAllWindows];
    }
}

char *MDPanel(int kind, const char *title) {
    @autoreleasepool {
        NSSavePanel *panel;
        if (kind == 2) {
            panel = [NSSavePanel savePanel];
            panel.nameFieldStringValue = [NSString stringWithUTF8String:title];
        } else {
            NSOpenPanel *open = [NSOpenPanel openPanel];
            open.canChooseDirectories = kind == 1;
            open.canChooseFiles = kind == 0;
            open.title = [NSString stringWithUTF8String:title];
            panel = open;
        }
        if ([panel runModal] != NSModalResponseOK) return NULL;
        return strdup(panel.URL.fileSystemRepresentation);
    }
}

int MDConfirm(const char *title, const char *details, int english) {
    @autoreleasepool {
        NSAlert *a = [[[NSAlert alloc] init] autorelease];
        a.messageText = [NSString stringWithUTF8String:title];
        a.informativeText = [NSString stringWithUTF8String:details];
        [a addButtonWithTitle:english ? @"Cancel" : @"取消"];
        [a addButtonWithTitle:english ? @"Confirm" : @"确认"];
        return [a runModal] == NSAlertSecondButtonReturn;
    }
}

#import <ImageIO/ImageIO.h>

// 在解码时按显示上限采样，避免把原尺寸照片常驻到渲染缓存。
int MDImage(const char *path, unsigned char *pixels, int size, int *width, int *height) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
        CGImageSourceRef source = CGImageSourceCreateWithURL((CFURLRef)url, NULL);
        if (!source) return 0;
        NSDictionary *options = @{
            (id)kCGImageSourceCreateThumbnailFromImageAlways: @YES,
            (id)kCGImageSourceCreateThumbnailWithTransform: @YES,
            (id)kCGImageSourceThumbnailMaxPixelSize: @(size),
        };
        CGImageRef image = CGImageSourceCreateThumbnailAtIndex(source, 0, (CFDictionaryRef)options);
        CFRelease(source);
        if (!image) return 0;
        size_t w = CGImageGetWidth(image), h = CGImageGetHeight(image);
        if (w > size || h > size || !w || !h) {
            CGImageRelease(image);
            return 0;
        }
        CGColorSpaceRef colors = CGColorSpaceCreateDeviceRGB();
        CGContextRef ctx = CGBitmapContextCreate(pixels, w, h, 8, w * 4, colors,
            kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
        CGColorSpaceRelease(colors);
        if (ctx) {
            CGContextDrawImage(ctx, CGRectMake(0, 0, w, h), image);
            CGContextRelease(ctx);
            *width = (int)w;
            *height = (int)h;
        }
        CGImageRelease(image);
        return ctx != NULL;
    }
}
