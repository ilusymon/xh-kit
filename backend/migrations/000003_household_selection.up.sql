CREATE TABLE household_selection (
  user_id BIGINT PRIMARY KEY,
  household_id BIGINT NOT NULL,
  FOREIGN KEY (household_id,user_id) REFERENCES household_member(household_id,user_id)
) ENGINE=InnoDB;
