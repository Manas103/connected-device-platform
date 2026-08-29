class CreateAuditLogs < ActiveRecord::Migration[7.1]
  def change
    create_table :audit_logs do |t|
      t.references :application, null: true, foreign_key: true
      t.references :device, null: true, foreign_key: true
      t.string :action, null: false
      t.string :scope_used
      t.string :command
      t.integer :counter
      t.boolean :accepted, null: false, default: false
      t.string :reason

      t.timestamps
    end
    add_index :audit_logs, :created_at
  end
end
