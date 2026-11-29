"""Compile-independent UI contract checks; physical UI acceptance remains a separate gate."""
from pathlib import Path
import unittest
ROOT=Path(__file__).resolve().parents[1]
class CameraContract(unittest.TestCase):
 def test_explicit_permission_library_fallback_and_cancel(self):
  source=(ROOT/'App/CoachCamera.swift').read_text() if (ROOT/'App/CoachCamera.swift').exists() else ''
  for required in ['AVCaptureDevice.requestAccess(for: .video)', 'PHPickerViewController', 'imagePickerControllerDidCancel', 'kCGImageSourceCreateThumbnailWithTransform', 'ownerID', 'generation', 'pickerGeneration', 'guard ticket == pickerGeneration else { return }']:
   self.assertIn(required,source)
 def test_camera_copy_acknowledges_explicit_upload(self):
  for language in ['en','de','ru','es','fr']:
   value=(ROOT/f'App/{language}.lproj/InfoPlist.strings').read_text()
   self.assertIn('Coach',value)
 def test_camera_reuses_plus_and_preview(self):
  view=(ROOT/'App/CoachView.swift').read_text()
  self.assertIn('CoachCameraSheet',view)
  self.assertIn('coach-photo-preview',view)
  self.assertIn('coach.camera',view)
  self.assertIn('guard cameraPresentation?.id == presentation.id else { return }',view)
 def test_synthetic_fixture_requires_explicit_opt_in_and_real_normalizer(self):
  source=(ROOT/'App/CoachCamera.swift').read_text()
  self.assertIn('KM_SIMULATOR_COACH_PHOTO_FIXTURE',source)
  self.assertIn('coachPhotoPixels(raw)',source)
  self.assertIn('coach-photo-synthetic',source)
  view=(ROOT/'App/CoachView.swift').read_text()
  self.assertIn('coach-photo-preview-image',view)
 def test_generated_fixture_pixels_do_not_depend_on_screen_scale(self):
  source=(ROOT/'App/CoachCamera.swift').read_text()
  fixture=source.split('KM_SIMULATOR_COACH_PHOTO_FIXTURE',1)[1].split('#endif',1)[0]
  self.assertIn('fixtureFormat.scale = 1',fixture)
  self.assertIn('format: fixtureFormat',fixture)
if __name__=='__main__':unittest.main()
