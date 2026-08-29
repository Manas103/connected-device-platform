# This file is auto-generated from the current state of the database. Instead
# of editing this file, please use the migrations feature of Active Record to
# incrementally modify your database, and then regenerate this schema definition.
#
# This file is the source Rails uses to define your schema when running `bin/rails
# db:schema:load`. When creating a new database, `bin/rails db:schema:load` tends to
# be faster and is potentially less error prone than running all of your
# migrations from scratch. Old migrations may fail to apply correctly if those
# migrations use external dependencies or application code.
#
# It's strongly recommended that you check this file into your version control system.

ActiveRecord::Schema[7.1].define(version: 2026_08_29_191308) do
  # These are extensions that must be enabled in order to support this database
  enable_extension "plpgsql"

  create_table "access_tokens", force: :cascade do |t|
    t.bigint "application_id", null: false
    t.string "token_digest", null: false
    t.string "scopes", default: "", null: false
    t.datetime "expires_at", null: false
    t.datetime "revoked_at"
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["application_id"], name: "index_access_tokens_on_application_id"
    t.index ["token_digest"], name: "index_access_tokens_on_token_digest", unique: true
  end

  create_table "applications", force: :cascade do |t|
    t.string "name", null: false
    t.string "client_id", null: false
    t.string "client_secret_digest", null: false
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["client_id"], name: "index_applications_on_client_id", unique: true
  end

  create_table "audit_logs", force: :cascade do |t|
    t.bigint "application_id"
    t.bigint "device_id"
    t.string "action", null: false
    t.string "scope_used"
    t.string "command"
    t.integer "counter"
    t.boolean "accepted", default: false, null: false
    t.string "reason"
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["application_id"], name: "index_audit_logs_on_application_id"
    t.index ["created_at"], name: "index_audit_logs_on_created_at"
    t.index ["device_id"], name: "index_audit_logs_on_device_id"
  end

  create_table "devices", force: :cascade do |t|
    t.string "name", null: false
    t.string "external_id", null: false
    t.string "secret_key", null: false
    t.integer "last_issued_counter", default: 0, null: false
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["external_id"], name: "index_devices_on_external_id", unique: true
  end

  add_foreign_key "access_tokens", "applications"
  add_foreign_key "audit_logs", "applications"
  add_foreign_key "audit_logs", "devices"
end
