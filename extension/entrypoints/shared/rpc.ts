type JSONRPCRequestBase<M extends string, P extends Record<string, any> | undefined = undefined> = {
    jsonrpc: "2.0";
    id?: string
    method: M;
    params?: P
}

export type RequestResizeTTY = JSONRPCRequestBase<"tty.resize", {
    tty: string;
    cols: number;
    rows: number;
}>

export type RequestCreateTTY = JSONRPCRequestBase<"tty.create", {
    mode?: "app" | "shell";
    app?: string;
}>

export type RequestAttachTTY = JSONRPCRequestBase<"tty.attach", {
    id: string;
}>

export type RequestDestroyTTY = JSONRPCRequestBase<"tty.destroy", {
    id: string;
}>

export type RequestGetXtermConfig = JSONRPCRequestBase<"xterm.getConfig", undefined>;

export type RequestConfigGet = JSONRPCRequestBase<"config.get", undefined>;

export type RequestConfigSet = JSONRPCRequestBase<"config.set", {
    config: Record<string, unknown>;
}>;

export type RequestDoctorRun = JSONRPCRequestBase<"doctor.run", undefined>;

type JSONRPCResponseBase<T extends Record<string, any> = Record<string, any>> = {
    jsonrpc: "2.0";
    id: string;
    result: T;
} | {
    jsonrpc: "2.0";
    id: string;
    error: {
        code: number;
        message: string;
        data?: Record<string, any>;
    }
}

export type JSONRPCResponse = {
    jsonrpc: "2.0";
    id: string;
    result?: Record<string, any>;
    error?: {
        code: number;
        message: string;
        data?: Record<string, any>;
    };
}

export type ResponseGetXtermConfig = JSONRPCResponseBase

export type ResponseCreateTTY = JSONRPCResponseBase<{
    id: string;
    url: string;
}>

export type ResponseAttachTTY = ResponseCreateTTY

export type ResponseConfigGet = JSONRPCResponseBase<{
    config: Record<string, unknown>;
    themes: string[];
    apps: string[];
    path: string;
}>

export type ResponseConfigSet = JSONRPCResponseBase<{
    config: Record<string, unknown>;
}>

export type ResponseDoctorRun = JSONRPCResponseBase<{
    ok: boolean;
    message: string;
}>