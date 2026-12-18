#import <Cocoa/Cocoa.h>
#import "host_darwin.h"

int MDIcon(const char *path, unsigned char *pixels, int size) {
    @autoreleasepool {
        NSString *name = [NSString stringWithUTF8String:path];
        NSImage *image = [name hasPrefix:@"symbol:"] ?
            [NSImage imageWithSystemSymbolName:[name substringFromIndex:7] accessibilityDescription:nil] :
            [[[NSImage alloc] initWithContentsOfFile:name] autorelease];
        if (!image) return 0;
        CGColorSpaceRef colors = CGColorSpaceCreateDeviceRGB();
        CGContextRef ctx = CGBitmapContextCreate(pixels, size, size, 8, size * 4, colors,
            kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
        CGColorSpaceRelease(colors);
        if (!ctx) return 0;
        [NSGraphicsContext saveGraphicsState];
        [NSGraphicsContext setCurrentContext:[NSGraphicsContext graphicsContextWithCGContext:ctx flipped:NO]];
        CGFloat scale = size / MAX(image.size.width, image.size.height);
        NSSize s = NSMakeSize(image.size.width * scale, image.size.height * scale);
        [image drawInRect:NSMakeRect((size-s.width)/2, (size-s.height)/2, s.width, s.height)];
        if ([name hasPrefix:@"symbol:"]) {
            [[NSColor systemBlueColor] setFill];
            NSRectFillUsingOperation(NSMakeRect(0, 0, size, size), NSCompositingOperationSourceIn);
        }
        [NSGraphicsContext restoreGraphicsState];
        CGContextRelease(ctx);
        return 1;
    }
}

#ifdef MD_PREPARE_ICONS
// 平台图标的显示尺寸和像素格式固定，构建时直接生成Viva可用的位图。
int main(int argc, char **argv) {
    for (int i = 1; i < argc; ++i) {
        unsigned char pixels[40 * 40 * 4] = {0};
        if (!MDIcon(argv[i], pixels, 40)) return 1;
        if (fwrite(pixels, 1, sizeof(pixels), stdout) != sizeof(pixels)) return 1;
    }
    return 0;
}
#endif
