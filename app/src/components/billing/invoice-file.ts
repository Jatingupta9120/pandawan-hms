// Print / share the server-rendered GST invoice HTML.
import * as Print from 'expo-print';
import * as Sharing from 'expo-sharing';
import * as WebBrowser from 'expo-web-browser';
import { Platform } from 'react-native';

import { api, ApiError } from '@/lib/api';

const htmlPath = (id: number | string) => `/api/invoices/${id}/html`;

async function fetchHtml(id: number | string): Promise<string> {
  let res: Response;
  try {
    res = await fetch(api.url(htmlPath(id), true));
  } catch {
    throw new ApiError(0, 'Cannot reach server to load the invoice');
  }
  if (!res.ok) throw new ApiError(res.status, `Could not load invoice (HTTP ${res.status})`);
  return res.text();
}

/** On web, expo-print only prints the current window — open the invoice page instead. */
async function openOnWeb(id: number | string) {
  const url = api.url(htmlPath(id), true);
  if (globalThis.open) globalThis.open(url, '_blank');
  else await WebBrowser.openBrowserAsync(url);
}

export async function printInvoice(id: number | string) {
  if (Platform.OS === 'web') return openOnWeb(id);
  await Print.printAsync({ html: await fetchHtml(id) });
}

export async function shareInvoicePdf(id: number | string, invoiceNumber: string) {
  if (Platform.OS === 'web') return openOnWeb(id);
  const { uri } = await Print.printToFileAsync({ html: await fetchHtml(id) });
  if (!(await Sharing.isAvailableAsync())) throw new Error('Sharing is not available on this device');
  await Sharing.shareAsync(uri, { mimeType: 'application/pdf', UTI: 'com.adobe.pdf', dialogTitle: `Invoice ${invoiceNumber}` });
}
