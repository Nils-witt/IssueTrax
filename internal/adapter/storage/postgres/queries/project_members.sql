-- name: GetProjectMember :one
SELECT project_id, user_id, role, created_at
FROM project_members
WHERE project_id = @project_id AND user_id = @user_id;

-- name: ListProjectMembers :many
SELECT project_id, user_id, role, created_at
FROM project_members
WHERE project_id = @project_id;

-- name: PutProjectMember :exec
INSERT INTO project_members (project_id, user_id, role, created_at)
VALUES (@project_id, @user_id, @role, @created_at)
ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role;

-- name: DeleteProjectMember :exec
DELETE FROM project_members WHERE project_id = @project_id AND user_id = @user_id;

-- name: GetProjectRolesOfUser :many
-- Every project with its default role and the user's membership role
-- ('none' without membership).
SELECT p.key, p.default_role, coalesce(m.role, 'none')::text AS member_role
FROM projects p
LEFT JOIN project_members m ON m.project_id = p.id AND m.user_id = @user_id;
