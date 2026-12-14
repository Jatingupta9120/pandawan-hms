// ID photo capture: camera on device, photo library on web or when camera is denied.
import * as ImagePicker from 'expo-image-picker';
import { Platform } from 'react-native';

import { api, apiConfig } from '@/lib/api';
import type { Guest, OcrResult } from '@/lib/types';

export type PickedImage = { uri: string; mimeType: string };

const OPTIONS: ImagePicker.ImagePickerOptions = { mediaTypes: ['images'], quality: 0.6 };

export async function pickIdImage(): Promise<PickedImage | null> {
  let result: ImagePicker.ImagePickerResult | null = null;
  if (Platform.OS !== 'web') {
    const perm = await ImagePicker.requestCameraPermissionsAsync();
    if (perm.granted) result = await ImagePicker.launchCameraAsync(OPTIONS);
  }
  if (!result) result = await ImagePicker.launchImageLibraryAsync(OPTIONS);
  const asset = result.canceled ? undefined : result.assets[0];
  if (!asset) return null;
  const mimeType = asset.mimeType === 'image/png' ? 'image/png' : 'image/jpeg';
  return { uri: asset.uri, mimeType };
}

export function ocrIdImage(img: PickedImage) {
  return api.upload<OcrResult>('/api/kyc/ocr', img.uri, 'image', img.mimeType);
}

export function uploadGuestKyc(guestId: number, img: PickedImage) {
  return api.upload<Guest>(`/api/guests/${guestId}/kyc`, img.uri, 'image', img.mimeType);
}

/** Authenticated expo-image source for a guest's stored ID; `version` busts the cache after a re-upload. */
export function kycImageSource(guestId: number, version = 0) {
  return {
    uri: api.url(`/api/guests/${guestId}/kyc?v=${version}`),
    headers: { Authorization: `Bearer ${apiConfig.token ?? ''}` },
  };
}
