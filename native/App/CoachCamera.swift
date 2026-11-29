import SwiftUI
import AVFoundation
import PhotosUI
import ImageIO
import UniformTypeIdentifiers

/// Explicit capture only. Picking never sends a Coach request or saves to Photos.
struct CoachCameraSheet: View {
    let ownerID: String
    let generation: Int
    let libraryFirst: Bool
    let selected: (Data, String, Int) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var pickerGeneration = UUID()
    @State private var camera = false
    @State private var library = false
    @State private var status = ""
    var body: some View {
        VStack(spacing: 16) {
            if !status.isEmpty { Text(status).font(.callout) }
            Button("coach.camera") { Task { await takePhoto() } }
            Button("coach.photo") { pickerGeneration = UUID(); library = true }
            Button("coach.cancel") { dismiss() }
            #if targetEnvironment(simulator)
            if ProcessInfo.processInfo.environment["KM_SIMULATOR_COACH_PHOTO_FIXTURE"] == "1",
               ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "coach-camera" {
                Button {
                    let fixtureFormat = UIGraphicsImageRendererFormat(); fixtureFormat.scale = 1
                    let image = UIGraphicsImageRenderer(size: CGSize(width: 80, height: 40), format: fixtureFormat).image { context in
                        UIColor.red.setFill(); context.fill(CGRect(x: 0, y: 0, width: 40, height: 40))
                        UIColor.blue.setFill(); context.fill(CGRect(x: 40, y: 0, width: 40, height: 40))
                    }
                    guard let cg = image.cgImage, let raw = UIImage(cgImage: cg, scale: 1, orientation: .right).jpegData(compressionQuality: 0.9),
                          let data = coachPhotoPixels(raw), let oriented = UIImage(data: data),
                          oriented.size.width == 40, oriented.size.height == 80 else { return }
                    selected(data, ownerID, generation); dismiss()
                } label: { Text(verbatim: "Use synthetic photo · no vision") }.accessibilityIdentifier("coach-photo-synthetic")
            }
            #endif
        }.padding()
            .presentationDetents([.medium])
            .task { if libraryFirst { pickerGeneration = UUID(); library = true } else { await takePhoto() } }
            .sheet(isPresented: $camera, onDismiss: { pickerGeneration = UUID() }) {
                let ticket = pickerGeneration
                CoachCameraPicker { image in
                    guard ticket == pickerGeneration else { return }
                    camera = false
                    guard let image else { status = AppL10n.text("coach.photo.fallback"); return }
                    guard let raw = image.jpegData(compressionQuality: 0.9), let data = coachPhotoPixels(raw) else { status = AppL10n.text("coach.photo.invalid"); return }
                    selected(data, ownerID, generation); dismiss()
                }
            }
            .sheet(isPresented: $library, onDismiss: { pickerGeneration = UUID() }) {
                let ticket = pickerGeneration
                CoachLibraryPicker { raw in
                    guard ticket == pickerGeneration else { return }
                    library = false
                    guard let raw else { return }
                    guard let data = coachPhotoPixels(raw) else { status = AppL10n.text("coach.photo.invalid"); return }
                    selected(data, ownerID, generation); dismiss()
                }
            }
    }
    @MainActor private func takePhoto() async {
        pickerGeneration = UUID()
        let ticket = pickerGeneration
        guard UIImagePickerController.isSourceTypeAvailable(.camera) else { status = AppL10n.text("coach.photo.fallback"); return }
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized: camera = true
        case .notDetermined:
            let granted = await AVCaptureDevice.requestAccess(for: .video)
            guard ticket == pickerGeneration else { return }
            if granted { camera = true } else { status = AppL10n.text("coach.photo.fallback") }
        default: status = AppL10n.text("coach.photo.fallback")
        }
    }
}

// Bounded thumbnail decoder applies all EXIF orientations. Drawing emits pixels only.
private func coachPhotoPixels(_ raw: Data) -> Data? {
    guard raw.count <= 20 * 1024 * 1024,
          let source = CGImageSourceCreateWithData(raw as CFData, [kCGImageSourceShouldCache: false] as CFDictionary),
          CGImageSourceGetCount(source) == 1,
          let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
          let width = properties[kCGImagePropertyPixelWidth] as? Int,
          let height = properties[kCGImagePropertyPixelHeight] as? Int,
          width > 0, height > 0, width <= 8192, height <= 8192, width * height <= 32_000_000,
          let cg = CGImageSourceCreateThumbnailAtIndex(source, 0, [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true, kCGImageSourceThumbnailMaxPixelSize: 1024] as CFDictionary) else { return nil }
    let format = UIGraphicsImageRendererFormat(); format.scale = 1; format.opaque = true
    let image = UIGraphicsImageRenderer(size: CGSize(width: cg.width, height: cg.height), format: format).image { context in
        UIColor.white.setFill(); context.fill(CGRect(x: 0, y: 0, width: cg.width, height: cg.height))
        UIImage(cgImage: cg).draw(at: .zero)
    }
    guard let data = image.jpegData(compressionQuality: 0.8), data.count <= 512 * 1024 else { return nil }
    return data
}

private struct CoachCameraPicker: UIViewControllerRepresentable {
    let completed: (UIImage?) -> Void
    func makeCoordinator() -> Coordinator { Coordinator(completed) }
    func makeUIViewController(context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController(); picker.sourceType = .camera; picker.delegate = context.coordinator; return picker
    }
    func updateUIViewController(_ picker: UIImagePickerController, context: Context) {}
    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        let completed: (UIImage?) -> Void
        init(_ completed: @escaping (UIImage?) -> Void) { self.completed = completed }
        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) { completed(nil) }
        func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) { completed(info[.originalImage] as? UIImage) }
    }
}
private struct CoachLibraryPicker: UIViewControllerRepresentable {
    let completed: (Data?) -> Void
    func makeCoordinator() -> Coordinator { Coordinator(completed) }
    func makeUIViewController(context: Context) -> PHPickerViewController {
        var config = PHPickerConfiguration(); config.filter = .images; config.selectionLimit = 1
        let picker = PHPickerViewController(configuration: config); picker.delegate = context.coordinator; return picker
    }
    func updateUIViewController(_ picker: PHPickerViewController, context: Context) {}
    final class Coordinator: NSObject, PHPickerViewControllerDelegate {
        let completed: (Data?) -> Void
        init(_ completed: @escaping (Data?) -> Void) { self.completed = completed }
        func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
            guard let provider = results.first?.itemProvider else { completed(nil); return }
            provider.loadDataRepresentation(forTypeIdentifier: UTType.image.identifier) { [self] data, _ in
                Task { @MainActor in completed(data) }
            }
        }
    }
}
