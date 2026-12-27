import { State } from "../../bindings/umbra-factory/internal/deploy/models";
import type { DeployRecord } from "./api";
import type { Look } from "./build";

export function deployLook(deploy: DeployRecord): Look {
  switch (deploy.state) {
    case State.Running:
      return { status: "running", label: "Deploying" };
    case State.Finished:
      return { status: "done", label: "Finished, not verified" };
    case State.Stopped:
      return { status: "failed", label: "Stopped" };
    case State.Interrupted:
      return { status: "failed", label: "Interrupted" };
    default:
      return { status: "failed", label: "Failed" };
  }
}
