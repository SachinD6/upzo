export function canMutate(role?: string) {
  return role === "admin" || role === "member";
}

export function isAdmin(role?: string) {
  return role === "admin";
}
