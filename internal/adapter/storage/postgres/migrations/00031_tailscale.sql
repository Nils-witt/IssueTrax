-- +goose Up
-- The Tailscale module: a multi module describing a device's membership in a
-- tailnet by control server, tailnet address, client version, exit node
-- offer and advertised subnet routes. Like network interfaces, one instance
-- per item may be primary.
ALTER TABLE item_type_module_defaults DROP CONSTRAINT item_type_module_defaults_module_check,
    ADD CONSTRAINT item_type_module_defaults_module_check
        CHECK (module IN ('hardware', 'network_host', 'purchase', 'sim_card', 'wwan', 'operating_system', 'sip_client', 'bluetooth',
                          'network_interface', 'tailscale'));

ALTER TABLE storage_item_modules DROP CONSTRAINT storage_item_modules_module_check,
    ADD CONSTRAINT storage_item_modules_module_check
        CHECK (module IN ('hardware', 'network_host', 'purchase', 'sim_card', 'wwan', 'operating_system', 'sip_client', 'bluetooth',
                          'network_interface', 'tailscale'));

ALTER TABLE storage_item_modules DROP CONSTRAINT storage_item_modules_primary_multi,
    ADD CONSTRAINT storage_item_modules_primary_multi CHECK (NOT is_primary OR module IN ('network_interface', 'tailscale'));

-- ip is NULL when unknown and always a single host address. routes are
-- distinct networks without host bits (cidr), in input order.
CREATE TABLE module_tailscale (
    module_id      uuid PRIMARY KEY REFERENCES storage_item_modules (id) ON DELETE CASCADE,
    control_server text NOT NULL DEFAULT '',
    ip             inet CHECK (masklen(ip) = CASE family(ip) WHEN 4 THEN 32 ELSE 128 END),
    version        text NOT NULL DEFAULT '',
    exit_node      boolean NOT NULL DEFAULT false,
    routes         cidr[] NOT NULL DEFAULT '{}'
);

-- +goose Down
DELETE FROM storage_item_modules WHERE module = 'tailscale';
DELETE FROM item_type_module_defaults WHERE module = 'tailscale';

DROP TABLE module_tailscale;

ALTER TABLE storage_item_modules DROP CONSTRAINT storage_item_modules_primary_multi,
    ADD CONSTRAINT storage_item_modules_primary_multi CHECK (NOT is_primary OR module = 'network_interface');

ALTER TABLE storage_item_modules DROP CONSTRAINT storage_item_modules_module_check,
    ADD CONSTRAINT storage_item_modules_module_check
        CHECK (module IN ('hardware', 'network_host', 'purchase', 'sim_card', 'wwan', 'operating_system', 'sip_client', 'bluetooth',
                          'network_interface'));

ALTER TABLE item_type_module_defaults DROP CONSTRAINT item_type_module_defaults_module_check,
    ADD CONSTRAINT item_type_module_defaults_module_check
        CHECK (module IN ('hardware', 'network_host', 'purchase', 'sim_card', 'wwan', 'operating_system', 'sip_client', 'bluetooth',
                          'network_interface'));
