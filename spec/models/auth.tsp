namespace Aether;

enum UserRole {
  admin: "admin",
  member: "member",
}

model User {
  id: Uuid;
  username: string;
  email: string;
  role: UserRole;
  createdAt: utcDateTime;
}

model Profile {
  id: Uuid;
  userId: Uuid;
  name: string;
  avatarUrl?: string;
  accentColor: string;
  hasPin: boolean;
  isKids: boolean;
  maxContentRating?: string;
  preferences?: ProfilePreferences;
  createdAt: utcDateTime;
}

model RegisterRequest {
  username: string;
  email: string;
  password: string;
}

model LoginRequest {
  username: string;
  password: string;
}

model RefreshTokenRequest {
  refreshToken: string;
}

model AuthResponse {
  accessToken: string;
  refreshToken: string;
  expiresIn: int64;
  user: User;
  activeProfile?: Profile;
}

model CreateProfileRequest {
  name: string;
  avatarUrl?: string;
  accentColor?: string;
  pin?: string;
  isKids?: boolean;
}

model SelectProfileRequest {
  pin?: string;
}

model ProfileListResponse {
  items: Profile[];
}

model DeviceCodeStartRequest {
  deviceName: string;
}

model DeviceCodeStartResponse {
  deviceCode: string;
  userCode: string;
  expiresIn: int32;
  intervalSeconds: int32;
}

model DeviceCodeAuthorizeRequest {
  userCode: string;
  profileId?: Uuid;
}

model DeviceCodePollRequest {
  deviceCode: string;
}

enum DeviceCodeStatus {
  pending: "pending",
  authorized: "authorized",
  expired: "expired",
}

model DeviceCodePollResponse {
  status: DeviceCodeStatus;
  auth?: AuthResponse;
}

model LogoutRequest {
  refreshToken: string;
}

model ChangePasswordRequest {
  currentPassword: string;
  newPassword: string;
}

model UserListResponse {
  items: User[];
}

model UpdateUserRoleRequest {
  role: UserRole;
}
