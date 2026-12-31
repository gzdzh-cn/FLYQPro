//go:build darwin && !ios

package clip

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

static int putImage(void *buf, int len) {
 @autoreleasepool {
  NSData *png=[NSData dataWithBytes:buf length:len];
  NSBitmapImageRep *rep=[NSBitmapImageRep imageRepWithData:png];
  if(!rep) return 0;
  NSPasteboardItem *item=[[[NSPasteboardItem alloc] init] autorelease];
  if(![item setData:png forType:NSPasteboardTypePNG]) return 0;
  NSData *tiff=[rep TIFFRepresentation];
  if(tiff) [item setData:tiff forType:NSPasteboardTypeTIFF];
  NSPasteboard *pb=[NSPasteboard generalPasteboard];
  [pb clearContents];
  return [pb writeObjects:@[item]];
 }
}
static void *readImage(int *size, int *files) {
 @autoreleasepool {
  NSPasteboard *pb=[NSPasteboard generalPasteboard];
  NSArray *urls=[pb readObjectsForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}];
  NSData *data=nil;
  if(urls.count) {
   *files=1;
   data=[NSJSONSerialization dataWithJSONObject:[urls valueForKey:@"path"] options:0 error:nil];
  } else {
   data=[pb dataForType:NSPasteboardTypePNG];
   if(!data) {
    NSData *tiff=[pb dataForType:NSPasteboardTypeTIFF];
    if(tiff && tiff.length <= 104857600) {
      NSBitmapImageRep *rep=[NSBitmapImageRep imageRepWithData:tiff];
      if(rep.pixelsHigh>0 && rep.pixelsWide<=48000000/rep.pixelsHigh)
       data=[rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    }
   }
  }
  if(!data.length) return NULL;
  if(data.length>104857600){ *size=-1; return NULL; }
  void *out=malloc(data.length);
  if(out){ memcpy(out,data.bytes,data.length); *size=(int)data.length; }
  return out;
 }
}
*/
import "C"
import (
	"encoding/json"
	"errors"
	"unsafe"
)

func Write(b []byte) error {
	if len(b) == 0 || C.putImage(unsafe.Pointer(&b[0]), C.int(len(b))) == 0 {
		return errors.New("图片写入剪贴板失败")
	}
	return nil
}
func Read() ([]string, []byte, error) {
	var size, files C.int
	p := C.readImage(&size, &files)
	if size < 0 {
		return nil, nil, invalid
	}
	if p == nil {
		return nil, nil, nil
	}
	defer C.free(p)
	data := C.GoBytes(p, size)
	if files != 0 {
		var paths []string
		err := json.Unmarshal(data, &paths)
		return paths, nil, err
	}
	return nil, data, nil
}
