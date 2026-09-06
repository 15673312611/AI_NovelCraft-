ALTER TABLE prompt_templates
    ADD COLUMN prompt_key VARCHAR(128) NULL COMMENT '业务绑定键' AFTER description,
    ADD COLUMN variables TEXT NULL COMMENT '变量说明' AFTER prompt_key;

CREATE UNIQUE INDEX uk_prompt_templates_prompt_key
    ON prompt_templates(prompt_key);
