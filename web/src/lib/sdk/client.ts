/**
 * dropla
 * (devel)
 * DO NOT MODIFY - This file has been generated using oazapfts.
 * See https://www.npmjs.com/package/oazapfts
 */
import * as Oazapfts from "@oazapfts/runtime";
import * as QS from "@oazapfts/runtime/query";
export const defaults: Oazapfts.Defaults<Oazapfts.CustomHeaders> = {
    headers: {},
    baseUrl: "/"
};
const oazapfts = Oazapfts.runtime(defaults);
export const servers = {};
export type LoginInput = {
    password: string;
    username: string;
};
export type UserDto = {
    id: string;
    isAdmin: boolean;
    quotaBytes?: number;
    username: string;
};
export type Field = {
    /** Name of the JSON field or parameter, such as members[0].userId */
    field: string;
    message: string;
};
export type Problem = {
    /** Stable text for programs */
    code: string;
    /** Text for a person */
    detail?: string;
    /** Wrong fields of the input */
    errors?: Field[];
    requestId: string;
    status: number;
    title: string;
};
export type ChangePasswordInput = {
    currentPassword?: string;
    newPassword: string;
};
export type SetupStatusDto = {
    setupRequired: boolean;
};
export type SetupInput = {
    isAdmin?: boolean;
    password: string;
    username: string;
};
export type InstanceConfigDto = {
    maxRequestBytes: number;
};
export type PublicFileDto = {
    downloadPath: string;
    name: string;
    size: number;
};
export type ShareMode = "send" | "upload_box";
export type PublicShareDto = {
    files: PublicFileDto[];
    mode: ShareMode;
    requiresPassword: boolean;
    state: string;
    title: string;
    totalBytes: number;
    unlocked: boolean;
    zipPath: string;
};
export type UnlockInput = {
    password: string;
};
export type FinaliseInput = {
    uploadSessionId: string;
};
export type UploadOutcomeDto = {
    accepted: boolean;
    name: string;
    reason: string;
    size: number;
};
export type FinalizeResultDto = {
    outcomes: UploadOutcomeDto[];
};
export type ShareFileDto = {
    byOwner: boolean;
    contentType: string;
    downloadPath: string;
    id: string;
    name: string;
    size: number;
    uploadedAt: string;
    uploaderLabel: string;
};
export type ShareDto = {
    createdAt: string;
    downloads: number;
    expired: boolean;
    expiresAt?: string;
    files: ShareFileDto[];
    hasPassword: boolean;
    id: string;
    maxBytes?: number;
    maxDownloads?: number;
    maxFiles?: number;
    mode: ShareMode;
    notifyEnabled: boolean;
    notifyLastError: string;
    notifyLastErrorAt?: string;
    notifyUrl: string;
    password: string;
    path: string;
    publicUrl: string;
    title: string;
    totalBytes: number;
};
export type CreateShareInput = {
    expiresInDays?: number;
    maxBytes?: number;
    maxDownloads?: number;
    maxFiles?: number;
    mode: ShareMode;
    notifyUrl?: string;
    password?: string;
    title?: string;
};
export type UpdateShareInput = {
    expiresInDays?: number;
    maxBytes?: number;
    maxDownloads?: number;
    maxFiles?: number;
    notifyEnabled?: boolean;
    notifyUrl?: string;
    password?: string;
    title?: string;
};
export type StorageRowDto = {
    quotaBytes: number;
    shareCount: number;
    usedBytes: number;
    userId: string;
    username: string;
};
export type StorageOverviewDto = {
    freeBytes: number;
    users: StorageRowDto[];
};
export type AccessTokenDto = {
    createdAt: string;
    id: string;
    lastUsedAt?: string;
    name: string;
};
export type CreateTokenInput = {
    name: string;
};
export type AccessTokenCreatedDto = {
    command: string;
    id: string;
    name: string;
    token: string;
};
export type UsageDto = {
    quotaBytes: number;
    shareCount: number;
    usedBytes: number;
};
export type CreateUserDto = {
    isAdmin?: boolean;
    password: string;
    username: string;
};
export type ResetUserPasswordInput = {
    currentPassword?: string;
    newPassword: string;
};
export type SetQuotaInput = {
    quotaBytes: number | null;
};
export function login(loginInput: LoginInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/login", oazapfts.json({
        ...opts,
        method: "POST",
        body: loginInput
    })));
}
export function logout(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/logout", {
        ...opts,
        method: "POST"
    }));
}
export function getCurrentUser(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/me", {
        ...opts
    }));
}
export function changePassword(changePasswordInput: ChangePasswordInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/password", oazapfts.json({
        ...opts,
        method: "POST",
        body: changePasswordInput
    })));
}
export function getSetupStatus(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SetupStatusDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/setup", {
        ...opts
    }));
}
export function setup(setupInput: SetupInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/auth/setup", oazapfts.json({
        ...opts,
        method: "POST",
        body: setupInput
    })));
}
export function getInstanceConfig(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: InstanceConfigDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/config", {
        ...opts
    }));
}
export function getPublicShare(token: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: PublicShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/s/${encodeURIComponent(token)}`, {
        ...opts
    }));
}
export function unlockShare(token: string, unlockInput: UnlockInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: PublicShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/s/${encodeURIComponent(token)}/unlock`, oazapfts.json({
        ...opts,
        method: "POST",
        body: unlockInput
    })));
}
export function finaliseUpload(token: string, finaliseInput: FinaliseInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: FinalizeResultDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/s/${encodeURIComponent(token)}/uploads/finalise`, oazapfts.json({
        ...opts,
        method: "POST",
        body: finaliseInput
    })));
}
export function getShares(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ShareDto[];
    } | {
        status: number;
        data: Problem;
    }>("/api/shares/", {
        ...opts
    }));
}
export function createShare(createShareInput: CreateShareInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: ShareDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/shares/", oazapfts.json({
        ...opts,
        method: "POST",
        body: createShareInput
    })));
}
export function deleteShare(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
export function getShare(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
export function updateShare(id: string, updateShareInput?: UpdateShareInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateShareInput
    })));
}
export function downloadShareZip(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Blob;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}/all.zip`, {
        ...opts
    }));
}
export function downloadShareFile(id: string, fileId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Blob;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}/f/${encodeURIComponent(fileId)}`, {
        ...opts
    }));
}
export function deleteShareFile(id: string, fileId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}/files/${encodeURIComponent(fileId)}`, {
        ...opts,
        method: "DELETE"
    }));
}
export function rotateShareLink(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/shares/${encodeURIComponent(id)}/rotate-link`, {
        ...opts,
        method: "POST"
    }));
}
export function getStorageOverview(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: StorageOverviewDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/storage/", {
        ...opts
    }));
}
export function getAccessTokens(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AccessTokenDto[];
    } | {
        status: number;
        data: Problem;
    }>("/api/tokens/", {
        ...opts
    }));
}
export function createAccessToken(createTokenInput: CreateTokenInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: AccessTokenCreatedDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/tokens/", oazapfts.json({
        ...opts,
        method: "POST",
        body: createTokenInput
    })));
}
export function deleteAccessToken(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/tokens/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
export function getUploadSessionShare(sessionId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ShareDto;
    } | {
        status: number;
        data: Problem;
    }>(`/api/upload-sessions/${encodeURIComponent(sessionId)}/share`, {
        ...opts
    }));
}
export function getUsage(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UsageDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/usage/", {
        ...opts
    }));
}
export function getUsers(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserDto[];
    } | {
        status: number;
        data: Problem;
    }>("/api/users/", {
        ...opts
    }));
}
export function createUser(createUserDto: CreateUserDto, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: UserDto;
    } | {
        status: number;
        data: Problem;
    }>("/api/users/", oazapfts.json({
        ...opts,
        method: "POST",
        body: createUserDto
    })));
}
export function deleteUser(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/users/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
export function resetUserPassword(id: string, resetUserPasswordInput: ResetUserPasswordInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/users/${encodeURIComponent(id)}/password`, oazapfts.json({
        ...opts,
        method: "POST",
        body: resetUserPasswordInput
    })));
}
export function setUserQuota(id: string, setQuotaInput: SetQuotaInput, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/users/${encodeURIComponent(id)}/quota`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: setQuotaInput
    })));
}
export function downloadPublicZip(token: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Blob;
    } | {
        status: number;
        data: Problem;
    }>(`/s/${encodeURIComponent(token)}/all.zip`, {
        ...opts
    }));
}
