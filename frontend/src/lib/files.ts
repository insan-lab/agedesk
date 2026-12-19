// Native file dialogs (Go side) with typed filters. "" = cancelled.
import { api, call, type app } from './api';

type Filter = { displayName: string; pattern: string };

function dlg(title: string, opts: { defaultName?: string; defaultDir?: string; filters?: Filter[] } = {}): app.FileDialog {
  return { title, ...opts } as app.FileDialog;
}

export function openFile(title: string, filters?: Filter[]): Promise<string> {
  return call(api.System.OpenFileDialog(dlg(title, { filters })));
}

export function saveFile(title: string, defaultName: string, filters?: Filter[]): Promise<string> {
  return call(api.System.SaveFileDialog(dlg(title, { defaultName, filters })));
}
