-- 製作者署名（CRF-07）：製作當下的角色名稱，不是製作出來的裝備留空。
ALTER TABLE character_equipment ADD COLUMN maker text NOT NULL DEFAULT '';
