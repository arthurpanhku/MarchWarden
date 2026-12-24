// Renders a square SVG to a PNG of a given pixel size using Cocoa's own SVG
// support, so the committed application icons can be regenerated from
// assets/warden-app-icon.svg without any third-party rasterizer.
import Cocoa

let arguments = CommandLine.arguments
guard arguments.count == 4, let size = Int(arguments[3]), size > 0, size <= 4096 else {
    FileHandle.standardError.write(Data("usage: render-svg SOURCE.svg OUTPUT.png SIZE\n".utf8))
    exit(2)
}
guard let image = NSImage(contentsOf: URL(fileURLWithPath: arguments[1])) else {
    FileHandle.standardError.write(Data("Cannot load icon source: \(arguments[1])\n".utf8))
    exit(1)
}
guard let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size,
                                 bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true,
                                 isPlanar: false, colorSpaceName: .deviceRGB,
                                 bytesPerRow: 0, bitsPerPixel: 0) else {
    FileHandle.standardError.write(Data("Cannot allocate a \(size)x\(size) bitmap\n".utf8))
    exit(1)
}
NSGraphicsContext.saveGraphicsState()
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
NSGraphicsContext.current?.imageInterpolation = .high
image.draw(in: NSRect(x: 0, y: 0, width: size, height: size), from: .zero,
           operation: .sourceOver, fraction: 1)
NSGraphicsContext.restoreGraphicsState()
guard let png = rep.representation(using: .png, properties: [:]) else {
    FileHandle.standardError.write(Data("Cannot encode PNG\n".utf8))
    exit(1)
}
try png.write(to: URL(fileURLWithPath: arguments[2]))
