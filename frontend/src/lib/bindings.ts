// Thin typed wrappers around the Wails-generated bindings and runtime events.
import {
  GetConfig, SaveConfig, DetectTarget, StartJob, CancelJob, Jobs,
  SaveCookie, OAuthLogin, OAuthConnected, ListMyBoards, DownloadMyBoard,
  PickFolder, OpenFolder,
} from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { config, pinterest, downloader } from '../../wailsjs/go/models';

export type Config = config.Config;
export type Target = pinterest.Target;
export type Board = pinterest.Board;
export type JobSnapshot = downloader.JobSnapshot;

// ItemEvent and LogEvent are pushed over the event bus (not bound returns).
export interface ItemEvent {
  jobId: string;
  pinId: string;
  thumb: string;
  file: string;
  type: string;
  width: number;
  height: number;
  skipped: boolean;
  error: string;
}

export interface LogEvent {
  jobId: string;
  msg: string;
}

export {
  GetConfig, SaveConfig, DetectTarget, StartJob, CancelJob, Jobs,
  SaveCookie, OAuthLogin, OAuthConnected, ListMyBoards, DownloadMyBoard,
  PickFolder, OpenFolder, EventsOn,
};
